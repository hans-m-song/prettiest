import json,time
from pathlib import Path
import run_provider_comparison as h

def main():
    server = h.LspClient("pyrefly-single-token", [h.PYREFLY, "lsp", "--indexing-mode", "lazy-blocking", "--build-system-blocking"])
    result = {}
    try:
        caps = server.initialize()
        result["text_document_sync"] = caps.get("capabilities", {}).get("textDocumentSync")
        server.open(h.PROVIDER_URI, h.PROVIDER_V1)
        server.open(h.CONSUMER_URI, h.CONSUMER)
        result["initial_consumer_diagnostics"] = h.diagnostic_summary(server.wait_diagnostics(h.CONSUMER_URI, 0, 5) or {})
        result["initial_consumer_hover"] = server.hover(h.CONSUMER_URI, 2, 15)["text"]
        cursor = len(server.notifications)
        server.notify("textDocument/didChange", {
            "textDocument": {"uri": h.PROVIDER_URI, "version": 2},
            "contentChanges": [
                {"range": {"start": {"line": 3, "character": 21}, "end": {"line": 3, "character": 27}}, "text": "int"},
            ],
        })
        time.sleep(0.5)
        result["provider_hover_after_edit"] = server.hover(h.PROVIDER_URI, 3, 10)["text"]
        result["provider_diagnostics_after_edit"] = h.diagnostic_summary(server.wait_diagnostics(h.PROVIDER_URI, cursor, 0.2) or {})
        result["consumer_diagnostics_after_edit"] = h.diagnostic_summary(server.wait_diagnostics(h.CONSUMER_URI, cursor, 0.2) or {})
        result["consumer_hover_after_provider_edit"] = server.hover(h.CONSUMER_URI, 2, 15)["text"]
        server.notify("textDocument/didChange", {
            "textDocument": {"uri": h.CONSUMER_URI, "version": 2},
            "contentChanges": [{"text": h.CONSUMER}],
        })
        time.sleep(0.3)
        result["consumer_hover_after_consumer_change"] = server.hover(h.CONSUMER_URI, 2, 15)["text"]
        result["disk_provider_unchanged"] = Path(h.ROOT / "provider_probe" / "provider.py").read_text() == h.PROVIDER_V1
    finally:
        server.shutdown()
    print(json.dumps(result, indent=2))
    Path("/Volumes/Data/tmp/prettiest-python-provider-comparison-20261125/pyrefly-single-token.json").write_text(json.dumps(result, indent=2)+"\n")

if __name__ == "__main__":
    main()
