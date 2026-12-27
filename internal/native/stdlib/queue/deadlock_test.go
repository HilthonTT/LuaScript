package queue_test

import (
	"testing"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

// A wait nothing could end used to be a fatal "all goroutines are asleep".
func TestUnendableChannelWaitsRaise(t *testing.T) {
	v := runQueue(t, `
		local queue = require("queue")
		recv_ok, recv_err = pcall(function() return queue.channel(1):receive() end)
		send_ok, send_err = pcall(function()
			local ch = queue.channel(1)
			ch:send("fits")
			ch:send("does not")
		end)
		has_recv = recv_err:find("deadlock") ~= nil
		has_send = send_err:find("deadlock") ~= nil
		fired = queue.after(5, "ding"):receive()
	`)
	for name, want := range map[string]vm.Value{
		"recv_ok": false, "send_ok": false, "has_recv": true, "has_send": true, "fired": "ding",
	} {
		if got := v.Globals.Get(name); got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
}
