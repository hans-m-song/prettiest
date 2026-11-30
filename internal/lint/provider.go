package lint

import "context"

func runProvider(ctx context.Context, cwd string, target Target, provider string) (ProviderResult, []Finding, *ProviderFailure) {
	switch provider {
	case ProviderPython:
		return runPython(ctx, target)
	case ProviderTerraform:
		return runTerraform(ctx, cwd, target)
	case ProviderTerraformValidate:
		return runTerraformValidate(ctx, cwd, target)
	case ProviderJSONSyntax:
		return runJSONSyntax(ctx, target)
	case ProviderGoVet:
		return runGoVet(ctx, cwd, target)
	case ProviderGolangCILint:
		return runGolangCILint(ctx, cwd, target)
	case ProviderESLint:
		return runESLint(ctx, target)
	case ProviderTSGo:
		return runTSGo(ctx, target)
	default:
		return ProviderResult{Provider: provider}, nil, &ProviderFailure{
			Provider: provider,
			Message:  "provider is not implemented",
		}
	}
}
