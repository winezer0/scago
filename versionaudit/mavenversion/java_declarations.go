package mavenversion

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/winezer0/scago/inventory"
)

// DiagnosticJavaDeclaration identifies POM Java evidence, not a confirmed runtime.
const DiagnosticJavaDeclaration = "mvn_java_version_declaration"

type javaXMLNode struct {
	name, text string
	line       int
	children   []*javaXMLNode
	parent     *javaXMLNode
}

// JavaDeclarations collects explicit Java properties, compiler configuration and
// toolchain versions from every profile. Dependency/plugin artifact versions are
// deliberately excluded. Unresolved expressions retain their original evidence.
func JavaDeclarations(data []byte, path string) ([]inventory.Diagnostic, []string) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	root := &javaXMLNode{}
	stack := []*javaXMLNode{root}
	previous := int64(0)
	line := 1
	for {
		offset := decoder.InputOffset()
		line += bytes.Count(data[previous:offset], []byte{'\n'})
		previous = offset
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil
		}
		switch value := token.(type) {
		case xml.StartElement:
			if len(stack) > 256 {
				return nil, nil
			}
			n := &javaXMLNode{name: value.Name.Local, line: line}
			parent := stack[len(stack)-1]
			n.parent = parent
			parent.children = append(parent.children, n)
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			stack[len(stack)-1].text += string(value)
		}
	}
	var diagnostics []inventory.Diagnostic
	var candidates []string
	var walk func(*javaXMLNode, map[string]string, string, []string)
	walk = func(node *javaXMLNode, inherited map[string]string, profile string, parents []string) {
		props := inherited
		for _, child := range node.children {
			if child.name == "properties" {
				props = make(map[string]string, len(inherited))
				for k, v := range inherited {
					props[k] = v
				}
				for _, p := range child.children {
					props[p.name] = strings.TrimSpace(p.text)
				}
			}
			if node.name == "profile" && child.name == "id" {
				profile = strings.TrimSpace(child.text)
			}
		}
		if isJavaDeclaration(node, parents) {
			raw := strings.TrimSpace(node.text)
			resolved := raw
			for i := 0; i < 32; i++ {
				next := propertyExpression.ReplaceAllStringFunc(resolved, func(expr string) string {
					if v, ok := props[expr[2:len(expr)-1]]; ok {
						return v
					}
					return expr
				})
				if next == resolved {
					break
				}
				resolved = next
			}
			if raw != "" {
				line := node.line
				value := resolved
				if normalized, err := NormalizeJDKs(resolved); err == nil && normalized != "" && !strings.Contains(normalized, ",") {
					value = normalized
					candidates = append(candidates, normalized)
				}
				diagnostics = append(diagnostics, inventory.Diagnostic{Code: DiagnosticJavaDeclaration, Message: fmt.Sprintf("Java candidate %s from %s (%s); compiler declarations do not establish the Maven runtime", value, strings.Join(append(parents, node.name), "/"), raw), Severity: inventory.DiagnosticSeverityInfo, Category: inventory.DiagnosticPolicy, CoverageImpact: inventory.CoverageNone, POM: path, Profile: profile, Evidence: []inventory.Reference{{Kind: inventory.EvidenceManifest, OriginalName: raw, Location: &inventory.Location{Path: path, Line: &line, LineBase: 1, ColumnBase: -1}}}})
			}
		}
		for _, child := range node.children {
			walk(child, props, profile, append(append([]string(nil), parents...), node.name))
		}
	}
	walk(root, nil, "", nil)
	return diagnostics, candidates
}

var propertyExpression = regexp.MustCompile(`\$\{[^{}]+\}`)

func isJavaDeclaration(node *javaXMLNode, parents []string) bool {
	if len(parents) == 0 {
		return false
	}
	parent := parents[len(parents)-1]
	if parent == "properties" {
		switch node.name {
		case "java.version", "jdk.version", "maven.compiler.release", "maven.compiler.source", "maven.compiler.target":
			return true
		}
		return false
	}
	if node.name != "release" && node.name != "source" && node.name != "target" && node.name != "version" {
		return false
	}
	compiler, toolchains := false, false
	for p := node.parent; p != nil; p = p.parent {
		if p.name == "plugin" {
			for _, child := range p.children {
				if child.name == "artifactId" {
					compiler = child.text == "maven-compiler-plugin"
					toolchains = child.text == "maven-toolchains-plugin"
				}
			}
			break
		}
	}
	if !compiler && !toolchains {
		return false
	}
	// Only compiler/toolchain configuration is relevant, never a dependency's version.
	if parent == "jdkToolchain" || parent == "jdk" {
		return node.name == "version"
	}
	return parent == "configuration" && node.name != "version"
}
