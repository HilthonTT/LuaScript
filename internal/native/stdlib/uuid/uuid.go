package uuid

import (
	"crypto/rand"
	"fmt"
	"regexp"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

var uuidV4Pattern = regexp.MustCompile(
	`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-4[0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`,
)

func RegisterUUIDPreload(v *vm.VM) {
	native.Preload(v, "uuid", newUUID)
}

func newUUID() *vm.Table {
	methods := native.NewMethods("uuid:")

	methods.Add("v4", func(_ *vm.VM, _ []vm.Value) []vm.Value {
		var b [16]byte
		_, err := rand.Read(b[:])
		native.Must("uuid.v4", err)
		b[6] = (b[6] & 0x0f) | 0x40
		b[8] = (b[8] & 0x3f) | 0x80
		return []vm.Value{fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])}
	})

	methods.Add("is_valid", func(_ *vm.VM, args []vm.Value) []vm.Value {
		s := vm.StringArg("uuid.is_valid", 1, args)
		return []vm.Value{uuidV4Pattern.MatchString(s)}
	})

	return methods.Module("0.1.0").Table
}
