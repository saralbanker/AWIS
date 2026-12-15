package main

import (
	"strings"

	"github.com/awis/awis/internal/foundation"
)

func pilotApprovals(namespace string) map[string]foundation.Approval {
	switch namespace {
	case "pilot-notes":
		approvals := fixtureTrust("notes", "").Approvals
		approvals["assign-task@1.0.0"] = foundation.Approval{
			ContractSHA256: "9f0b76e42db8c8465fd412fd2e574e652f0acf7a59443b96e638b6f9582e6965", Handler: fixtureHandler(assignTask),
		}
		approvals["summarize-note@1.0.0"] = foundation.Approval{
			ContractSHA256: "0363df72fff9c865e4baaa0cd767df529c40afa9d1a942bfd94a7c09db72cbad", Handler: fixtureHandler(summarizeNote),
		}
		return approvals
	case "pilot-invoice":
		approvals := fixtureTrust("invoice", "").Approvals
		approvals["review-invoice@1.1.0"] = foundation.Approval{
			ContractSHA256: "bad2fd0a15fce037a4cb92d69ad3d5decdd2a624dade83e80ced1bf8bdaaaabc", Handler: fixtureHandler(reviewInvoiceV11),
		}
		approvals["archive-invoice@1.0.0"] = foundation.Approval{
			ContractSHA256: "84fc35fb79023e45b03572b4ec18ee228ca671a397d302cea449989a04db6743", Handler: fixtureHandler(archiveInvoice),
		}
		return approvals
	default:
		return nil
	}
}

func assignTask(in map[string]any) (map[string]any, error) {
	return map[string]any{"assignment": in["owner"].(string) + " | " + in["task"].(string)}, nil
}

func summarizeNote(in map[string]any) (map[string]any, error) {
	first, _, _ := strings.Cut(in["text"].(string), " ")
	return map[string]any{"summary": first}, nil
}

// The archive record is a string. The fixture does not write to an archive.
func archiveInvoice(in map[string]any) (map[string]any, error) {
	return map[string]any{"record": in["reference"].(string) + " | " + in["decision"].(string)}, nil
}

func reviewInvoiceV11(in map[string]any) (map[string]any, error) {
	return map[string]any{"decision": "review-queue:" + in["reference"].(string)}, nil
}
