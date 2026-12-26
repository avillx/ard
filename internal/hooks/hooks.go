package hooks

const _24kb = 24 * 1024

func NewAgentHooks(
	todoChecker todoSoloveChecker,
	r Replcaer,
) []any {
	return []any{
		NewUndoneTodoHook(todoChecker),
		NewContentSizeLimitHook(_24kb),
		NewNeverReadSecretsHook(r),
		NewNeverToolCallSecretsHook(r),
		NewNeverTypeSecretsHook(r),
	}
}
