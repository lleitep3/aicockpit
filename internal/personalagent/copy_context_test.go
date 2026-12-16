package personalagent

import (
	"testing"
)

func TestCopyNativeContext(t *testing.T) {
	input:=CopyContextInput{ProjectID:"demo",TaskID:"T1"}
	contract:=copyContextContract(input,"instructions",copyToolSpecs(),"model")
	c:=Conversation{NativeSessions:map[string]string{"codex":"native"},Turns:[]Turn{{ProviderID:"codex",NativeSessionID:"native",Status:"completed",CopyContext:&contract}}}
	for _,tc:=range []struct{name string;current CopyTurnContext;status string;want string}{
		{"matching",contract,"completed","native"},
		{"changed selection",copyContextContract(CopyContextInput{ProjectID:"other"},"instructions",copyToolSpecs(),"model"),"completed",""},
		{"changed instructions",copyContextContract(input,"updated",copyToolSpecs(),"model"),"completed",""},
		{"interrupted",contract,"interrupted",""},
	}{
		t.Run(tc.name,func(t *testing.T){c.Turns[0].Status=tc.status;got,_:=copyNativeContext(c,tc.current);if got!=tc.want{t.Fatalf("native=%q, want %q",got,tc.want)}})
	}
	c.Turns[0].CopyContext=nil
	if got,_:=copyNativeContext(c,contract);got!=""{t.Fatal("legacy thread reused")}
}

func TestCopyHistoryPaginatesAndKeepsRoles(t *testing.T) {
	c:=Conversation{Messages:[]Message{{ID:"1",Role:"user",Content:"a"},{ID:"2",Role:"assistant",Content:"b"},{ID:"3",Role:"user",Content:"c"},{ID:"4",Role:"user",Content:"current",TurnID:"new"}}}
	m,total:=copyHistory(c,"new",2,0)
	if total!=3||len(m)!=2||m[0]["id"]!="2"||m[1]["id"]!="3"{t.Fatalf("history=%v,total=%d",m,total)}
	m,total=copyHistory(c,"new",2,2)
	if total!=3||len(m)!=1||m[0]["id"]!="1"||m[0]["role"]!="user"{t.Fatalf("history=%v",m)}
}
