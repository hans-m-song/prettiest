package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/go-version"
	"github.com/hashicorp/hcl-lang/schema"
	terraform "github.com/hashicorp/terraform-schema/schema"
	"github.com/zclconf/go-cty/cty"
)

const schemaRevision = "7ff79f07f1f9"

type field struct {
	path, name, detail, labels string
	block, required            bool
	maxItems                   uint64
}
type interval struct {
	field
	since, before int
}

func collect(fields map[field]bool, path string, body *schema.BodySchema) {
	if body == nil {
		return
	}
	for name, attr := range body.Attributes {
		fields[field{path: path, name: name, detail: detail(attr.Constraint), required: attr.IsRequired}] = true
	}
	if ext := body.Extensions; ext != nil {
		if ext.Count {
			fields[field{path: path, name: "count", detail: "number"}] = true
		}
		if ext.ForEach {
			fields[field{path: path, name: "for_each", detail: "map or set"}] = true
		}
		if ext.DynamicBlocks {
			fields[field{path: path, name: "dynamic", block: true, labels: "block_type"}] = true
		}
	}
	for name, block := range body.Blocks {
		var labels []string
		for _, label := range block.Labels {
			labels = append(labels, strings.ReplaceAll(label.Name, " ", "_"))
		}
		maximum := block.MaxItems
		if name == "lifecycle" && path != "" ||
			path == "terraform" && (name == "backend" || name == "required_providers") {
			maximum = 1
		}
		fields[field{path: path, name: name, block: true, labels: strings.Join(labels, " "), required: block.MinItems != 0, maxItems: maximum}] = true
		child := name
		if path != "" {
			child = path + "." + name
		}
		collect(fields, child, block.Body)
		if child == "terraform.backend" || child == "resource.provisioner" || child == "removed.provisioner" {
			for key, childBody := range block.DependentBody {
				var dependency schema.DependencyKeys
				if err := json.Unmarshal([]byte(key), &dependency); err != nil {
					panic(err)
				}
				if len(dependency.Labels) != 1 || dependency.Labels[0].Index != 0 ||
					len(dependency.Attributes) != 0 || childBody.IsDeprecated {
					continue
				}
				collect(fields, child+":"+dependency.Labels[0].Value, childBody)
			}
		}
	}
}

func addLanguageFields(fields map[field]bool, release int) {
	// Terraform LS merges the dynamically typed default into the core schema
	// only after reading the declaration. Here we only need the field name.
	// Terraform v1.15.8, internal/configs/named_values.go.
	fields[field{path: "variable", name: "default", detail: "value"}] = true
	if release >= 1_015_000 {
		// https://developer.hashicorp.com/terraform/language/v1.15.x/block/module#ignore_nested_deprecations
		fields[field{path: "module", name: "ignore_nested_deprecations", detail: "boolean"}] = true
	}
	if release >= 1_016_000 {
		// Terraform v1.16.0, internal/configs/resource.go and the release notes.
		fields[field{path: "resource.lifecycle", name: "destroy", detail: "boolean"}] = true
		fields[field{path: "resource.lifecycle.action_trigger", name: "on_failure"}] = true
	}
}

func detail(c schema.Constraint) string {
	switch c := c.(type) {
	case schema.TypeDeclaration:
		return "type constraint"
	case schema.Reference:
		return "reference"
	case schema.Set:
		return "set"
	case schema.List:
		return "list"
	case schema.Map, schema.Object:
		return "object"
	case schema.Tuple:
		return "tuple"
	case schema.TypeAwareConstraint:
		if t, ok := c.ConstraintType(); ok {
			switch t {
			case cty.DynamicPseudoType, cty.NilType:
				return ""
			case cty.Bool:
				return "boolean"
			default:
				return t.FriendlyName()
			}
		}
	}
	return ""
}

func main() {
	output := flag.String("output", "", "write the formatted Go file here")
	versionSource := flag.String("versions", "", "path to the pinned schema/versions_gen.go")
	flag.Parse()
	if *output == "" || *versionSource == "" {
		flag.Usage()
		os.Exit(2)
	}
	source, err := os.ReadFile(*versionSource)
	if err != nil {
		panic(err)
	}
	pattern := regexp.MustCompile(`NewVersion\("([0-9]+\.[0-9]+\.[0-9]+)"\)`)
	// Keep the previous resource lifecycle candidates for the releases that
	// support them. The upstream schema pin predates Terraform 1.16 stable.
	releases := []*version.Version{
		version.Must(version.NewVersion("1.16.0")),
		version.Must(version.NewVersion("1.16.1")),
		version.Must(version.NewVersion("1.16.2")),
		version.Must(version.NewVersion("1.16.3")),
		version.Must(version.NewVersion("1.16.4")),
		version.Must(version.NewVersion("1.16.5")),
	}
	seen := make(map[string]bool, len(releases))
	for _, release := range releases {
		seen[release.String()] = true
	}
	for _, match := range pattern.FindAllStringSubmatch(string(source), -1) {
		release := version.Must(version.NewVersion(match[1]))
		if !seen[match[1]] && !release.LessThan(terraform.OldestAvailableVersion) {
			releases = append(releases, release)
			seen[match[1]] = true
		}
	}
	slices.SortFunc(releases, func(a, b *version.Version) int { return a.Compare(b) })
	active := make(map[field]int)
	var intervals []interval
	for _, release := range releases {
		ver := release.Segments()
		number := ver[0]*1000000 + ver[1]*1000 + ver[2]
		body, err := terraform.CoreModuleSchemaForVersion(release)
		if err != nil {
			panic(err)
		}
		fields := make(map[field]bool)
		collect(fields, "", body)
		addLanguageFields(fields, number)
		for old, since := range active {
			if !fields[old] {
				intervals = append(intervals, interval{old, since, number})
				delete(active, old)
			}
		}
		for value := range fields {
			if _, exists := active[value]; !exists {
				active[value] = number
			}
		}
	}
	for value, since := range active {
		intervals = append(intervals, interval{value, since, 0})
	}
	slices.SortFunc(intervals, func(a, b interval) int {
		if n := cmp.Compare(a.path, b.path); n != 0 {
			return n
		}
		if n := cmp.Compare(a.name, b.name); n != 0 {
			return n
		}
		if n := cmp.Compare(a.since, b.since); n != 0 {
			return n
		}
		if a.block != b.block {
			if a.block {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.detail, b.detail)
	})
	data, err := format.Source(render(releases, intervals))
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(*output, data, 0o644); err != nil {
		panic(err)
	}
}

func render(releases []*version.Version, intervals []interval) []byte {
	var output bytes.Buffer
	fmt.Fprintln(&output, "// Code generated by scripts/terraform-core-schema. DO NOT EDIT.")
	fmt.Fprintln(&output, "// Source: github.com/hashicorp/terraform-schema at "+schemaRevision)
	fmt.Fprintln(&output, "// CoreModuleSchemaForVersion and stable releases in schema/versions_gen.go.")
	fmt.Fprintln(&output, "// The generator records the source of supplemental Terraform CLI fields.")
	fmt.Fprintln(&output, "// Contains field names, types, labels, cardinalities and version ranges.")
	fmt.Fprintln(&output, "\npackage terraformnav")
	fmt.Fprintln(&output, "\nimport \"sync\"")
	latest := terraform.LatestAvailableVersion.Segments()
	fmt.Fprintf(&output, "\nconst latestCoreVersion = %d\n", latest[0]*1000000+latest[1]*1000+latest[2])
	fmt.Fprintln(&output, "\nconst coreReleases = `")
	minor := -1
	for _, release := range slices.Backward(releases) {
		ver := release.Segments()
		if current := ver[0]*1000 + ver[1]; current != minor {
			if minor != -1 {
				fmt.Fprintln(&output)
			}
			minor = current
		} else {
			fmt.Fprint(&output, " ")
		}
		fmt.Fprint(&output, release)
	}
	fmt.Fprintln(&output, "\n`")
	fmt.Fprintln(&output, "\nvar coreFields = sync.OnceValue(func() map[string][]coreField {")
	fmt.Fprintln(&output, "return map[string][]coreField{")
	path, opened := "", false
	for _, entry := range intervals {
		if !opened || entry.path != path {
			if opened {
				fmt.Fprintln(&output, "},")
			}
			fmt.Fprintf(&output, "%q: {\n", entry.path)
			path, opened = entry.path, true
		}
		fmt.Fprintf(&output, "{name: %q, since: %d", entry.name, entry.since)
		if entry.before != 0 {
			fmt.Fprintf(&output, ", before: %d", entry.before)
		}
		if entry.detail != "" {
			fmt.Fprintf(&output, ", detail: %q", entry.detail)
		}
		if entry.block {
			fmt.Fprint(&output, ", block: true")
		}
		if entry.labels != "" {
			fmt.Fprintf(&output, ", labels: %q", entry.labels)
		}
		if entry.required {
			fmt.Fprint(&output, ", required: true")
		}
		if entry.maxItems != 0 {
			fmt.Fprintf(&output, ", maxItems: %d", entry.maxItems)
		}
		fmt.Fprintln(&output, "},")
	}
	fmt.Fprintln(&output, "},\n}\n})")
	return output.Bytes()
}
