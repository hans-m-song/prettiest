package terraformnav

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"prettiest/internal/terraformdocs"
)

func TestResourceMemberCompletionIncludesReadableFields(t *testing.T) {
	dir := t.TempDir()
	schemaPath := filepath.Join(dir, "provider-schema.json")
	schema := `{"format_version":"1.0","provider_schemas":{"registry.terraform.io/hashicorp/aws":{"resource_schemas":{"aws_directoryservicedata_group":{"version":0,"block":{"attributes":{"id":{"type":"string","computed":true},"name":{"type":"string","optional":true},"secret":{"type":"string","optional":true,"write_only":true}},"block_types":{}}}}}}}`
	if err := os.WriteFile(schemaPath, []byte(schema), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog, err := terraformdocs.Open(schemaPath)
	if err != nil {
		t.Fatal(err)
	}

	mainPath := filepath.Join(dir, "main.tf")
	mainSource := `terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

resource "aws_directoryservicedata_group" "management_rdp" {}
`
	localsPath := filepath.Join(dir, "locals.tf")
	markedSource := `locals {
  ad_users = {
    songh = [aws_directoryservicedata_group.management_rdp.|]
  }
}
`
	before, after, found := strings.Cut(markedSource, "|")
	if !found {
		t.Fatal("missing completion marker")
	}
	localsSource := before + after

	var workspace Workspace
	index, err := workspace.Load(t.Context(), "", localsPath, map[string]string{
		mainPath:   mainSource,
		localsPath: localsSource,
	})
	if err != nil {
		t.Fatal(err)
	}
	site, err := CompletionAt(t.Context(), localsPath, localsSource, len(before))
	if err != nil {
		t.Fatal(err)
	}

	var resolvedProvider, resolvedConstraint string
	fields := site.ResourceMembers(index, localsPath, func(provider, constraint string) (*terraformdocs.Catalog, string) {
		resolvedProvider, resolvedConstraint = provider, constraint
		return catalog, "6.0.0"
	})
	if resolvedProvider != "registry.terraform.io/hashicorp/aws" || resolvedConstraint != "~> 6.0" {
		t.Fatalf("resolver called with %q, %q; want %q, %q", resolvedProvider, resolvedConstraint, "registry.terraform.io/hashicorp/aws", "~> 6.0")
	}

	var names []string
	for _, field := range fields {
		names = append(names, field.Name)
	}
	if !slices.Equal(names, []string{"id", "name"}) {
		t.Fatalf("ResourceMembers() names = %v, want computed id and readable name, without write-only secret", names)
	}
}
