package policy

type Engine struct{}

func (e *Engine) Evaluate(file File, policies []Policy) Decision {
	if len(policies) == 0 {
		return Decision{Action: "allow", Reason: "default_allow"}
	}

	for _, policy := range policies {
		rules := policy.Rules
		if rules.BlockMimeTypes != nil {
			for _, mime := range rules.BlockMimeTypes {
				if mime == file.MimeType {
					return Decision{Action: "block", Reason: "policy:" + policy.Name + ":block_mime_type"}
				}
			}
		}
		if rules.MaxSizeBytes != nil && file.SizeBytes > *rules.MaxSizeBytes {
			return Decision{Action: "block", Reason: "policy:" + policy.Name + ":max_size_bytes"}
		}
	}

	return Decision{Action: "allow", Reason: "policy_allow"}
}
