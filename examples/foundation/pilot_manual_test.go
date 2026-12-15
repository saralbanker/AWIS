//go:build linux || darwin

package main

var pilotManual = map[string]func(map[string]any) pilotResult{
	"clean-note": func(in map[string]any) pilotResult {
		var r pilotResult
		r.call("normalize", normalizeNote, map[string]any{"text": in["text"]})
		return r
	},
	"assigned-task": func(in map[string]any) pilotResult {
		var r pilotResult
		normalized := r.call("normalize", normalizeNote, map[string]any{"text": in["text"]})
		if r.code != "" {
			return r
		}
		task := r.call("draft", draftTask, map[string]any{"text": normalized["text"]})
		if r.code != "" {
			return r
		}
		r.call("assign", assignTask, map[string]any{"task": task["task"], "owner": in["owner"]})
		return r
	},
	"disposition-record": func(in map[string]any) pilotResult {
		var r pilotResult
		inspected := r.call("inspect", inspectInvoice, map[string]any{"reference": in["reference"]})
		if r.code != "" {
			return r
		}
		ref := inspected["reference"]
		if inspected["eligible"].(bool) {
			decision := r.call("review", reviewInvoice, map[string]any{"reference": ref})
			if r.code != "" {
				return r
			}
			r.call("archive-review", archiveInvoice, map[string]any{"reference": ref, "decision": decision["decision"]})
		} else {
			decision := r.call("hold", holdInvoice, map[string]any{"reference": ref})
			if r.code != "" {
				return r
			}
			r.call("archive-hold", archiveInvoice, map[string]any{"reference": ref, "decision": decision["decision"]})
		}
		return r
	},
	"disposition-record@1.1.0": func(in map[string]any) pilotResult {
		var r pilotResult
		inspected := r.call("inspect", inspectInvoice, map[string]any{"reference": in["reference"]})
		if r.code != "" {
			return r
		}
		ref := inspected["reference"]
		if inspected["eligible"].(bool) {
			decision := r.call("review", reviewInvoiceV11, map[string]any{"reference": ref})
			if r.code != "" {
				return r
			}
			r.call("archive-review", archiveInvoice, map[string]any{"reference": ref, "decision": decision["decision"]})
		} else {
			decision := r.call("hold", holdInvoice, map[string]any{"reference": ref})
			if r.code != "" {
				return r
			}
			r.call("archive-hold", archiveInvoice, map[string]any{"reference": ref, "decision": decision["decision"]})
		}
		return r
	},
	"supplied-task": func(in map[string]any) pilotResult {
		var r pilotResult
		r.call("draft", draftTask, map[string]any{"text": in["normalized"]})
		return r
	},
	"invoice-screen": func(in map[string]any) pilotResult {
		var r pilotResult
		r.call("inspect", inspectInvoice, map[string]any{"reference": in["reference"]})
		return r
	},
	"invoice-disposition": func(in map[string]any) pilotResult {
		var r pilotResult
		inspected := r.call("inspect", inspectInvoice, map[string]any{"reference": in["reference"]})
		if r.code != "" {
			return r
		}
		if inspected["eligible"].(bool) {
			r.call("review", reviewInvoice, map[string]any{"reference": inspected["reference"]})
		} else {
			r.call("hold", holdInvoice, map[string]any{"reference": inspected["reference"]})
		}
		return r
	},
	"invoice-disposition@1.1.0": func(in map[string]any) pilotResult {
		var r pilotResult
		inspected := r.call("inspect", inspectInvoice, map[string]any{"reference": in["reference"]})
		if r.code != "" {
			return r
		}
		if inspected["eligible"].(bool) {
			r.call("review", reviewInvoiceV11, map[string]any{"reference": inspected["reference"]})
		} else {
			r.call("hold", holdInvoice, map[string]any{"reference": inspected["reference"]})
		}
		return r
	},
	"note-summary": func(in map[string]any) pilotResult {
		var r pilotResult
		normalized := r.call("normalize", normalizeNote, map[string]any{"text": in["text"]})
		if r.code != "" {
			return r
		}
		r.call("summarize", summarizeNote, map[string]any{"text": normalized["text"]})
		return r
	},
	"review-record": func(in map[string]any) pilotResult {
		var r pilotResult
		inspected := r.call("inspect", inspectInvoice, map[string]any{"reference": in["reference"]})
		if r.code != "" {
			return r
		}
		ref := inspected["reference"]
		decision := r.call("review", reviewInvoice, map[string]any{"reference": ref})
		if r.code != "" {
			return r
		}
		r.call("archive", archiveInvoice, map[string]any{"reference": ref, "decision": decision["decision"]})
		return r
	},
	"review-record@1.1.0": func(in map[string]any) pilotResult {
		var r pilotResult
		inspected := r.call("inspect", inspectInvoice, map[string]any{"reference": in["reference"]})
		if r.code != "" {
			return r
		}
		ref := inspected["reference"]
		decision := r.call("review", reviewInvoiceV11, map[string]any{"reference": ref})
		if r.code != "" {
			return r
		}
		r.call("archive", archiveInvoice, map[string]any{"reference": ref, "decision": decision["decision"]})
		return r
	},
	"hold-record": func(in map[string]any) pilotResult {
		var r pilotResult
		inspected := r.call("inspect", inspectInvoice, map[string]any{"reference": in["reference"]})
		if r.code != "" {
			return r
		}
		ref := inspected["reference"]
		decision := r.call("hold", holdInvoice, map[string]any{"reference": ref})
		if r.code != "" {
			return r
		}
		r.call("archive", archiveInvoice, map[string]any{"reference": ref, "decision": decision["decision"]})
		return r
	},
	"supplied-assignment": func(in map[string]any) pilotResult {
		var r pilotResult
		r.call("assign", assignTask, map[string]any{"task": in["proposal"], "owner": in["owner"]})
		return r
	},
}
