package terraformnav

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDefinitionLinkOriginForQualifiedAddresses(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.tf")
	child := filepath.Join(dir, "child", "outputs.tf")
	const declarations = `variable "zone" {}
locals { label = "example" }
resource "aws_subnet" "app" {}
data "aws_vpc" "app" {}
module "network" { source = "./child" }
`
	const uses = "output \"result\" { value = [aws_subnet.app[var.zone].id, data.aws_vpc.app.id, local.label, module.network.vpc_id] }"
	var workspace Workspace
	index, err := workspace.Load(t.Context(), "", file, map[string]string{
		file:  declarations + uses,
		child: `output "vpc_id" { value = "example" }`,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ address, targetFile, declaration string }{
		{"aws_subnet.app", file, `resource "aws_subnet" "app"`},
		{"var.zone", file, `variable "zone"`},
		{"data.aws_vpc.app", file, `data "aws_vpc" "app"`},
		{"local.label", file, "label"},
		{"module.network", file, `module "network"`},
		{"vpc_id", child, `output "vpc_id"`},
	} {
		t.Run(tc.address, func(t *testing.T) {
			start := len(declarations) + strings.Index(uses, tc.address)
			want := Span{Start: start, End: start + len(tc.address)}
			declStart := strings.Index(index.Source(tc.targetFile), tc.declaration)
			for cursor := want.Start; cursor < want.End; cursor++ {
				origin, dest, ok := index.DefinitionLink(file, cursor)
				if !ok || origin != want || dest.Path != tc.targetFile || dest.Span.Start < declStart || dest.Span.End > declStart+len(tc.declaration) {
					t.Fatalf("cursor %d: got origin %v and target %v (resolved %v), want origin %v targeting %s", cursor, origin, dest, ok, want, tc.declaration)
				}
			}
		})
	}
}

func TestReferenceCountsForQualifiedAddresses(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.tf")
	child := filepath.Join(dir, "child", "main.tf")
	source := `resource "aws_vpc" "main" {}
data "aws_vpc" "main" {}
data "aws_subnet" "main" {}
module "main" { source = "./child" }
locals { uses = [aws_vpc.main.id, data.aws_vpc.main.id, data.aws_vpc.main.cidr_block, module.main] }
`
	var workspace Workspace
	index, err := workspace.Load(t.Context(), "", file, map[string]string{file: source, child: ""})
	if err != nil {
		t.Fatal(err)
	}

	lenses := index.Lenses(file)
	if len(lenses) != 3 {
		t.Fatalf("got %d lenses, want three referenced declarations", len(lenses))
	}
	for i, check := range []struct {
		decl  string
		use   string
		count int
	}{
		{`resource "aws_vpc" "main"`, "aws_vpc.main.id", 1},
		{`data "aws_vpc" "main"`, "data.aws_vpc.main.id", 2},
		{`module "main"`, "module.main", 1},
	} {
		name := strings.LastIndex(check.decl, "main")
		start := strings.Index(source, check.decl) + name
		want := Location{Path: file, Span: Span{Start: start, End: start + len("main")}}
		if lenses[i].Location != want || lenses[i].Count != check.count {
			t.Errorf("%s: got lens %+v, want %+v with count %d", check.decl, lenses[i], want, check.count)
		}
		pos := strings.Index(source, check.use) + strings.Index(check.use, "main")
		if defs := index.Definition(file, pos); len(defs) != 1 || defs[0] != want {
			t.Errorf("F12 on %s: got %v, want %v", check.use, defs, want)
		}
	}
}
