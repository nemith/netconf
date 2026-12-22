package rpc

import "testing"

func TestKillSession_MarshalXML(t *testing.T) {
	op := KillSession{SessionID: 42}
	const want = `<kill-session xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><session-id>42</session-id></kill-session>`
	checkOperationXML(t, op, want)
}

func TestKillSession_Call(t *testing.T) {
	checkOKCall(t, KillSession{SessionID: 123})
}
