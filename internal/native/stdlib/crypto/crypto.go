package crypto

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash"
	"math/big"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterCryptoPreload(v *vm.VM) {
	native.Preload(v, "crypto", newCrypto)
}

func newCrypto() *vm.Table {
	methods := native.NewMethods("crypto:")

	for name, newHash := range map[string]func() hash.Hash{
		"md5":    md5.New,
		"sha1":   sha1.New,
		"sha3":   func() hash.Hash { return sha3.New256() },
		"sha256": sha256.New,
		"sha512": sha512.New,
	} {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			h := newHash()
			h.Write([]byte(vm.StringArg("crypto."+name, 1, args)))
			return []vm.Value{hex.EncodeToString(h.Sum(nil))}
		})
	}

	methods.Add("hmac_sha256", func(_ *vm.VM, args []vm.Value) []vm.Value {
		key := vm.StringArg("crypto.hmac_sha256", 1, args)
		msg := vm.StringArg("crypto.hmac_sha256", 2, args)
		return []vm.Value{hex.EncodeToString(sign(sha256.New, key, msg))}
	})

	methods.Add("hmac", func(_ *vm.VM, args []vm.Value) []vm.Value {
		alg := vm.StringArg("crypto.hmac", 1, args)
		key := vm.StringArg("crypto.hmac", 2, args)
		msg := vm.StringArg("crypto.hmac", 3, args)
		return []vm.Value{hex.EncodeToString(sign(hashByName("crypto.hmac", alg), key, msg))}
	})

	methods.Add("password_hash", func(_ *vm.VM, args []vm.Value) []vm.Value {
		password := vm.StringArg("crypto.password_hash", 1, args)
		p := defaultArgonParams()
		if len(args) >= 2 && args[1] != nil {
			p = argonParamsFrom(vm.TableArg("crypto.password_hash", 2, args), p)
		}
		salt := make([]byte, p.saltLen)
		_, err := rand.Read(salt)
		native.Must("crypto.password_hash", err)
		return []vm.Value{encodeArgon(p, salt,
			argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, p.keyLen))}
	})

	methods.Add("password_verify", func(_ *vm.VM, args []vm.Value) []vm.Value {
		password := vm.StringArg("crypto.password_verify", 1, args)
		encoded := vm.StringArg("crypto.password_verify", 2, args)
		p, salt, want, ok := decodeArgon(encoded)
		if !ok {
			return []vm.Value{false}
		}
		got := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, uint32(len(want)))
		return []vm.Value{subtle.ConstantTimeCompare(got, want) == 1}
	})

	methods.Add("pbkdf2", func(_ *vm.VM, args []vm.Value) []vm.Value {
		password := vm.StringArg("crypto.pbkdf2", 1, args)
		salt := vm.StringArg("crypto.pbkdf2", 2, args)
		iter := vm.IntArg("crypto.pbkdf2", 3, args)
		keyLen := vm.IntArg("crypto.pbkdf2", 4, args)
		alg := vm.OptString("crypto.pbkdf2", 5, args, "sha256")
		if iter < 1 {
			panic(vm.Errorf("crypto.pbkdf2: iterations must be >= 1, got %d", iter))
		}
		if keyLen < 1 || keyLen > maxDerivedKeyLen {
			panic(vm.Errorf("crypto.pbkdf2: keylen must be between 1 and %d, got %d",
				maxDerivedKeyLen, keyLen))
		}
		key, err := pbkdf2.Key(hashByName("crypto.pbkdf2", alg), password, []byte(salt), int(iter), int(keyLen))
		native.Must("crypto.pbkdf2", err)
		return []vm.Value{string(key)}
	})

	methods.Add("random_int", func(_ *vm.VM, args []vm.Value) []vm.Value {
		n := vm.IntArg("crypto.random_int", 1, args)
		if n < 1 {
			panic(vm.Errorf("crypto.random_int: bound must be >= 1, got %d", n))
		}
		v, err := rand.Int(rand.Reader, big.NewInt(n))
		native.Must("crypto.random_int", err)
		return []vm.Value{v.Int64()}
	})

	methods.Add("hmac_verify", func(_ *vm.VM, args []vm.Value) []vm.Value {
		key := vm.StringArg("crypto.hmac_verify", 1, args)
		msg := vm.StringArg("crypto.hmac_verify", 2, args)
		expectedHex := vm.StringArg("crypto.hmac_verify", 3, args)
		expected, err := hex.DecodeString(expectedHex)
		if err != nil {
			return []vm.Value{false}
		}
		return []vm.Value{hmac.Equal(sign(sha256.New, key, msg), expected)}
	})

	methods.Add("constant_time_equal", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := vm.StringArg("crypto.constant_time_equal", 1, args)
		b := vm.StringArg("crypto.constant_time_equal", 2, args)
		return []vm.Value{subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1}
	})

	codecFn := func(family string, encode func([]byte) string, decode func(string) ([]byte, error)) {
		encName := family + "_encode"
		decName := family + "_decode"
		methods.Add(encName, func(_ *vm.VM, args []vm.Value) []vm.Value {
			s := vm.StringArg("crypto."+encName, 1, args)
			return []vm.Value{encode([]byte(s))}
		})
		methods.Add(decName, func(_ *vm.VM, args []vm.Value) []vm.Value {
			s := vm.StringArg("crypto."+decName, 1, args)
			out, err := decode(s)
			if err != nil {
				panic(vm.Errorf("crypto.%s: %s", decName, err.Error()))
			}
			return []vm.Value{string(out)}
		})
	}
	codecFn("base64", base64.StdEncoding.EncodeToString, base64.StdEncoding.DecodeString)
	codecFn("hex", hex.EncodeToString, hex.DecodeString)
	codecFn("base64url", base64.RawURLEncoding.EncodeToString, decodeBase64URL)

	methods.Add("random_bytes", func(_ *vm.VM, args []vm.Value) []vm.Value {
		n := vm.IntArg("crypto.random_bytes", 1, args)
		const maxRandomBytes = 64 * 1024 * 1024
		if n < 0 || n > maxRandomBytes {
			panic(vm.Errorf("crypto.random_bytes: count must be between 0 and %d, got %d", int64(maxRandomBytes), n))
		}
		buf := make([]byte, n)
		_, err := rand.Read(buf)
		native.Must("crypto.random_bytes", err)
		return []vm.Value{string(buf)}
	})

	return methods.Module("0.1.0").Table
}

const maxDerivedKeyLen = 1 << 20

func sign(newHash func() hash.Hash, key, msg string) []byte {
	mac := hmac.New(newHash, []byte(key))
	mac.Write([]byte(msg))
	return mac.Sum(nil)
}

func hashByName(site, name string) func() hash.Hash {
	switch strings.ToLower(name) {
	case "sha256":
		return sha256.New
	case "sha512":
		return sha512.New
	case "sha1":
		return sha1.New
	case "sha384":
		return sha512.New384
	case "md5":
		return md5.New
	}
	panic(vm.Errorf("%s: unsupported hash %q (want sha256, sha384, sha512, sha1 or md5)", site, name))
}

func decodeBase64URL(s string) ([]byte, error) {
	if strings.HasSuffix(s, "=") {
		return base64.URLEncoding.DecodeString(s)
	}
	return base64.RawURLEncoding.DecodeString(s)
}

type argonParams struct {
	time    uint32
	memory  uint32
	threads uint8
	keyLen  uint32
	saltLen uint32
}

func defaultArgonParams() argonParams {
	return argonParams{time: 3, memory: 64 * 1024, threads: 4, keyLen: 32, saltLen: 16}
}

// Upper bounds on argon2id cost parameters. argon2 allocates memory KiB up
// front, and password_verify takes the parameters from the stored hash, so an
// unbounded value there is a crash-the-process input (m=4294967295 asks for
// 4 TiB, which is a fatal out-of-memory, not a recoverable error).
const (
	maxArgonTime    = 1 << 10
	maxArgonMemory  = 1 << 20 // KiB, i.e. 1 GiB
	maxArgonKeyLen  = 1 << 10
	maxArgonSaltLen = 1 << 10
)

func argonParamsFrom(t *vm.Table, p argonParams) argonParams {
	getPositive := func(key string, dflt uint32, limit int64) uint32 {
		n, ok := vm.ToInteger(t.Get(key))
		if !ok || n < 1 {
			return dflt
		}
		if n > limit {
			panic(vm.Errorf("crypto.password_hash: %s must be at most %d, got %d", key, limit, n))
		}
		return uint32(n)
	}
	p.time = getPositive("time", p.time, maxArgonTime)
	p.memory = getPositive("memory", p.memory, maxArgonMemory)
	p.keyLen = getPositive("key_length", p.keyLen, maxArgonKeyLen)
	p.saltLen = getPositive("salt_length", p.saltLen, maxArgonSaltLen)
	if n, ok := vm.ToInteger(t.Get("threads")); ok && n >= 1 && n <= 255 {
		p.threads = uint8(n)
	}
	return p
}

func encodeArgon(p argonParams, salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.memory, p.time, p.threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key))
}

func decodeArgon(s string) (p argonParams, salt, key []byte, ok bool) {
	parts := strings.Split(s, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return p, nil, nil, false
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return p, nil, nil, false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return p, nil, nil, false
	}
	if p.memory == 0 || p.time == 0 || p.threads == 0 ||
		p.memory > maxArgonMemory || p.time > maxArgonTime {
		return p, nil, nil, false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return p, nil, nil, false
	}
	key, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) == 0 || len(key) > maxArgonKeyLen {
		return p, nil, nil, false
	}
	return p, salt, key, true
}
