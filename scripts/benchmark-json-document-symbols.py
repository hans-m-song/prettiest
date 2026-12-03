import hashlib
import argparse
import json
from pathlib import Path
import queue
import resource
import statistics
import subprocess
import sys
import threading
import time

parser = argparse.ArgumentParser(description="Compare both JSON document symbol response shapes over stdio")
parser.add_argument("--prettiest", required=True)
parser.add_argument("--json-server", required=True, help="VS Code jsonServerMain.js")
parser.add_argument("--trial", nargs=4, metavar=("LABEL","FIXTURE","HIERARCHICAL","WARM_REQUESTS"))
args = parser.parse_args()
server = {"Prettiest": [args.prettiest, "lsp"], "VS Code JSON": ["node", args.json_server, "--stdio"]}

def canonical(value):
    if isinstance(value, list):
        return [canonical(item) for item in value]
    if isinstance(value, dict):
        return {key: canonical(item) for key, item in value.items()
                if (key, item) != ("detail", "") and (key, item) != ("children", [])}
    return value

fixtures = {
    "extension":Path("extensions/vscode/package-lock.json"),
    "tree-sitter":Path("internal/format/testdata/json-fixtures/tree-sitter-web-lock/input.json.txt"),
    "npm":Path("internal/format/testdata/json-fixtures/npm-cli-lock/input.json.txt"),
}
def now():
    return time.perf_counter_ns()

def ms(s):
    return (now()-s)/1e6

class LSP:
    def __init__(self, command):
        self.proc = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        self.messages = queue.Queue()
        self.last_id=0
        threading.Thread(target=self.read, daemon=True).start()
    def read(self):
        stream=self.proc.stdout
        try:
            while True:
                headers={}
                while True:
                    line=stream.readline()
                    if not line:
                        return
                    if line in (b"\r\n",b"\n"):
                        break
                    k,v=line.decode().strip().split(":",1)
                    headers[k.lower()]=v.strip()
                body=stream.read(int(headers["content-length"]))
                self.messages.put(json.loads(body))
        except Exception as exc:
            self.messages.put(exc)
    def tell(self, method, params):
        self.send({"method":method,"params":params})
    def send(self, payload):
        data=json.dumps({"jsonrpc":"2.0",**payload},ensure_ascii=False).encode("utf-8")
        stream=self.proc.stdin
        stream.write(f"Content-Length: {len(data)}\r\n\r\n".encode("ascii"))
        stream.write(data)
        stream.flush()
    def next(self):
        msg=self.messages.get(timeout=15)
        if isinstance(msg,Exception):
            raise msg
        return msg
    def request(self, method, params):
        self.last_id+=1
        self.send({"id":self.last_id,"method":method,"params":params})
        observed=[]
        while True:
            msg=self.next()
            if msg.get("id")==self.last_id:
                return msg.get("result",msg.get("error")), observed
            observed.append(msg)
    def drain_analysis(self, observed, uri):
        while not any(o.get("method")=="textDocument/publishDiagnostics" and o.get("params",{}).get("uri")==uri for o in observed):
            observed=[self.next()]
    def stop(self):
        self.request("shutdown",None)
        self.tell("exit",None)
        self.proc.wait(timeout=15)
        if self.proc.returncode != 0:
            raise RuntimeError(f"exit status={self.proc.returncode}")
        return resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss / (1024*1024 if sys.platform == "darwin" else 1024)

def summary(result):
    if isinstance(result,dict):
        return result
    symbols = canonical(result)
    def count(symbols):
        return sum(1+count(item.get("children",[])) for item in symbols)
    normalized=json.dumps(symbols,sort_keys=True,ensure_ascii=False,separators=(",",":")).encode("utf-8")
    return {"count":count(symbols),"sha256":hashlib.sha256(normalized).hexdigest()}

def test(command, name, source, hierarchy, warms):
    start=now()
    lsp=LSP(command)
    uri=f"file:///prettiest-benchmark/{name}.json"
    cap={"documentSymbol":{"hierarchicalDocumentSymbolSupport":hierarchy},"publishDiagnostics":{"versionSupport":True}}
    try:
        initialization,_=lsp.request("initialize",{"capabilities":{"textDocument":cap}})
        init=ms(start)
        if not initialization.get("capabilities",{}).get("documentSymbolProvider"):
            raise RuntimeError(initialization)
        lsp.tell("initialized",{})
        start=now()
        lsp.tell("textDocument/didOpen",{"textDocument":{"uri":uri,"languageId":"json","version":1,"text":source}})
        initial,observed=lsp.request("textDocument/documentSymbol",{"textDocument":{"uri":uri}})
        opened=ms(start)
        lsp.drain_analysis(observed, uri)

        warm=[]
        for _ in range(warms):
            start=now()
            result,_=lsp.request("textDocument/documentSymbol",{"textDocument":{"uri":uri}})
            warm.append(ms(start))
            if result != initial:
                raise RuntimeError("response changed on identical text")
        start=now()
        position=source.index('"version"')
        before=source[:position]
        line=before.count("\n")
        char=len(before.rsplit("\n",1)[-1].encode("utf-16-le"))//2
        selection={"start":{"line":line,"character":char},"end":{"line":line,"character":char+9}}
        lsp.tell("textDocument/didChange",{"textDocument":{"uri":uri,"version":2},"contentChanges":[{"range":selection,"text":'"revision"'}]})
        edited,_=lsp.request("textDocument/documentSymbol",{"textDocument":{"uri":uri}})
        changed=ms(start)
        rss=lsp.stop()
        return {"init_ms":init,"open_ms":opened,"warm_ms":warm,"edit_ms":changed,"rss_mib":rss,"result":summary(initial),"edited":summary(edited)}
    finally:
        if lsp.proc.poll() is None:
            lsp.proc.terminate()
            lsp.proc.wait(timeout=5)

if __name__=="__main__":
    if args.trial:
        label, name, hierarchy, warms = args.trial
        source = fixtures[name].read_text(encoding="utf-8")
        print(json.dumps(test(server[label], name, source, hierarchy == "1", int(warms))))
        raise SystemExit
    for name,path in fixtures.items():
        source=path.read_text(encoding="utf-8")
        for hierarchy in [True,False]:
            all_values={}
            for label, command in server.items():
                trial = [sys.executable, __file__, "--prettiest", args.prettiest, "--json-server", args.json_server, "--trial", label, name, str(int(hierarchy)), "10" if name != "npm" else "4"]
                trials = [json.loads(subprocess.check_output(trial, text=True, timeout=30)) for _ in range(5 if name != "npm" else 3)]
                stat={key:round(statistics.median(session[key] for session in trials),3) for key in ["init_ms","open_ms","edit_ms","rss_mib"]}
                stat["warm_ms"]=round(statistics.median(n for session in trials for n in session["warm_ms"]),3)
                stat["rss_max_mib"]=round(max(session["rss_mib"] for session in trials),3)
                stat["result"]=trials[0]["result"]
                stat["edited"]=trials[0]["edited"]
                if any(x["result"]!=stat["result"] or x["edited"]!=stat["edited"] for x in trials):
                    raise RuntimeError(f"{label}/{name} returned nondeterministic results")
                all_values[label]=stat
            candidate, upstream = all_values.values()
            matches = ("sha256" in candidate["result"] and
                       candidate["edited"] != candidate["result"] and
                       candidate["result"] == upstream["result"] and
                       candidate["edited"] == upstream["edited"])
            print(json.dumps({"fixture": name, "bytes": len(source.encode("utf-8")),
                              "hierarchical": hierarchy, "evidence": all_values,
                              "matched_initial_and_edit": matches}), flush=True)
