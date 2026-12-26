package hooks

const _24kb = 24 * 1024

func NewAgentHooks(
	todoChecker todoSoloveChecker,
	r Replcaer,
) []any {
	return []any{
		&UndoneTodoHook{todoChecker: todoChecker},
		&ContentSizeLimitHook{limitBytes: _24kb},
		&NeverReadSecretsHook{r},
		&NeverToolCallSecretsHook{r},
		&NeverTypeSecretsHook{r},
	}
}
