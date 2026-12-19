package lxworker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/Markio520/Cloudy-Music/internal/lxwire"
	"os"
	"strings"
	"testing"
	"time"
)

func exercise(t *testing.T, job lxwire.Job, replies ...lxwire.Reply) ([]string, lxwire.Message) {
	t.Helper()
	var in, out bytes.Buffer
	enc := json.NewEncoder(&in)
	if err := enc.Encode(job); err != nil {
		t.Fatal(err)
	}
	for _, r := range replies {
		if err := enc.Encode(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(&in, &out, 500*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	var urls []string
	dec := json.NewDecoder(&out)
	for {
		var m lxwire.Message
		if err := dec.Decode(&m); err != nil {
			t.Fatal(err)
		}
		if m.Kind == "request" {
			urls = append(urls, m.URL)
			continue
		}
		if dec.More() || m.URL != "" || m.Kind == "error" && len(m.Data) > 0 && string(m.Data) != "null" {
			t.Fatal("unexpected output")
		}
		return urls, m
	}
}

const base = "https://fixture.invalid"

func TestOriginalLXFixtures(t *testing.T) {
	data, err := os.ReadFile("../../scripts/lxprobe/fixtures.mjs")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ env, action, quality, body, want string }{
		{"desktop", "search", "", "{\"tracks\":[{\"id\":\"17\",\"title\":\"星\"}]}", "[{\"id\":\"17\",\"title\":\"星\"}]"},
		{"desktop", "musicUrl", "128k", "{\"url\":\"demo\"}", "\"demo\""},
		{"desktop", "musicUrl", "flac", "{\"url\":\"demo\"}", "\"demo\""},
		{"desktop", "pic", "", "{\"url\":\"cover\"}", "\"cover\""},
		{"desktop", "lyric", "", "{\"text\":\"星\"}", "{\"lyric\":\"星\"}"},
		{"mobile", "musicUrl", "320k", "{\"url\":\"mobile\"}", "\"mobile\""},
	} {
		t.Run(tc.env+"_"+tc.action+"_"+tc.quality, func(t *testing.T) {
			script := strings.ReplaceAll(string(data), "export function", "function") + "\n" + tc.env + "(window.lx);"
			job := lxwire.Job{Script: script, Action: "init", Origin: base, Env: tc.env, Source: "demo", ID: "17", Keyword: "星", Quality: tc.quality}
			urls, m := exercise(t, job)
			if m.Kind != "result" || len(urls) != 0 || !bytes.Contains(m.Data, []byte(`"demo"`)) {
				t.Fatalf("init %s", m.Kind)
			}
			job.Action = tc.action
			urls, m = exercise(t, job, lxwire.Reply{Status: 200, Body: tc.body})
			q := "17"
			if tc.action == "search" {
				q = "%E6%98%9F"
			}
			if len(urls) != 1 || urls[0] != base+"/"+tc.action+"?q="+q+"&quality="+tc.quality || string(m.Data) != tc.want {
				t.Fatalf("requests=%v result=%s data=%s", urls, m.Kind, m.Data)
			}
			job.Source = "unregistered"
			urls, m = exercise(t, job)
			if len(urls) != 0 || m.Kind != "error" {
				t.Fatal("accepted unknown source")
			}
		})
	}
}

const register = `
lx.send("inited",{status:true,sources:{
 one:{type:"music",actions:["musicUrl"],qualitys:["128k"]},
 two:{type:"music",actions:["search","musicUrl"],qualitys:["128k"]}
}});
`

func TestSourceChoice(t *testing.T) {
	job := lxwire.Job{Script: register + `
globalThis.lx.on("request",async ({source,info})=>source+":"+info.type+":"+lx.env)
`, Action: "musicUrl"}
	_, m := exercise(t, job)
	if string(m.Data) != `"two:128k:desktop"` {
		t.Fatalf("wrong source %s", m.Data)
	}
	job.Source = "one"
	_, m = exercise(t, job)
	if string(m.Data) != `"one:128k:desktop"` {
		t.Fatal("explicit source ignored")
	}
	job.Quality = "flac"
	if _, m = exercise(t, job); m.Kind != "error" {
		t.Fatal("unsupported quality")
	}
}

func TestPolicyAndRedaction(t *testing.T) {
	for _, script := range []string{
		`throw new Error("do not print")`,
		`throw {toString(){while(true){}}}`,
		`new Function("return 7")()`,
		`eval("7")`,
		`(function(){}).constructor("return 7")()`,
		`(async function(){}).constructor("return 7")()`,
		`(function*(){}).constructor("return 7")()`,
		`lx.request("x",{method:"POST"},()=>{})`,
		`lx.request("x",{headers:{}},()=>{})`,
		`for(let i=0;i<9;i++)lx.request("x",{method:"GET"},()=>{})`,
		`return new Promise(()=>{})`,
		`return Promise.reject("do not print")`,
		`return JSON.parse("{bad data")`,
	} {
		job := lxwire.Job{Script: register + "lx.on('request',()=>{" + script + ";return 'unreachable'})", Action: "musicUrl"}
		urls, m := exercise(t, job)
		if m.Kind != "error" || len(urls) > 0 {
			t.Fatalf("expected refusal %s", script)
		}
	}
	job := lxwire.Job{Script: register + `
lx.on("request",()=>["process","require","fetch","XMLHttpRequest","WebSocket","Deno","console","Function","eval","setTimeout"].filter(k=>typeof window[k]!=="undefined").join(","))
`, Action: "musicUrl"}
	_, m := exercise(t, job)
	if string(m.Data) != `""` {
		t.Fatalf("unexpected globals %s", m.Data)
	}
}

func TestCancellationFailureAndQuota(t *testing.T) {
	job := lxwire.Job{Script: register + `
lx.on("request",()=>new Promise((resolve,reject)=>{
 const cancel=lx.request("skip",{},reject)
 cancel()
 lx.request("keep",{method:"GET"},(err,res,body)=>resolve(err?err.message:body))
}))
`, Action: "musicUrl"}
	urls, m := exercise(t, job, lxwire.Reply{Status: 503, Failed: true, Body: "sensitive"})
	if len(urls) != 1 || urls[0] != "keep" || string(m.Data) != `"request failed"` {
		t.Fatal("cancellation or error disclosure")
	}
	_, m = exercise(t, job, lxwire.Reply{Status: 200, Body: "plain text"})
	if string(m.Data) != `"plain text"` {
		t.Fatal("text response")
	}
	job.Script = register + `
lx.on("request",()=>new Promise((resolve,reject)=>{
 let n=0;
 function next(){if(++n>8)return resolve("done");lx.request("u"+n,{},next)}
 next()
}))
`
	replies := make([]lxwire.Reply, 8)
	for i := range replies {
		replies[i].Status = 200
	}
	urls, m = exercise(t, job, replies...)
	if len(urls) != 8 || string(m.Data) != `"done"` {
		t.Fatal("quota boundary")
	}
	for i, u := range urls {
		if u != fmt.Sprint("u", i+1) {
			t.Fatal("order")
		}
	}
}

func TestInterruption(t *testing.T) {
	for _, script := range []string{`while(true){}`, register + `lx.on("request",()=>{for(;;){}})`, register + `lx.on("request",()=>{function f(){return f()} return f()})`} {
		var in, out bytes.Buffer
		json.NewEncoder(&in).Encode(lxwire.Job{Script: script, Action: "musicUrl"})
		if err := run(&in, &out, 100*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		var m lxwire.Message
		if json.Unmarshal(out.Bytes(), &m) != nil || m.Kind != "error" {
			t.Fatal("expected interruption")
		}
	}
}
