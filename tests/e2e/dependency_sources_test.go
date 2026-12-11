// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Open-MBEE/SysPI/internal/project"
)

func TestDependencySourcesVerifyLocalGraph(t *testing.T) {
	bin := syspiBinary(t)
	root := t.TempDir()
	power := t.TempDir()
	drive := t.TempDir()
	write(t, power, project.ProjectFile, `{"name":"power","version":"1.0.0"}`)
	write(t, power, "Power.sysml", "package Power;\n")
	write(t, drive, project.ProjectFile, fmt.Sprintf(`{"name":"drive","version":"1.0.0","usage":[{"resource":%q}]}`, filepath.ToSlash(power)))
	write(t, drive, "Drive.sysml", "package Drive;\n")
	write(t, root, project.ProjectFile, fmt.Sprintf(`{"name":"vehicle","version":"1.0.0","usage":[{"resource":%q}]}`, filepath.ToSlash(drive)))
	write(t, root, "Vehicle.sysml", "part def <v> Vehicle;\n")
	sh(t, root, bin, "install")
	exported := sh(t, root, bin, "dependency-sources")
	for _, name := range []string{"Drive.sysml", "Power.sysml"} {
		if !strings.Contains(exported, name) {
			t.Fatalf("dependency export missing %s: %s", name, exported)
		}
	}
	if strings.Contains(exported, "Vehicle.sysml") {
		t.Fatalf("dependency export contains a project source: %s", exported)
	}
	if err := os.Remove(filepath.Join(power, project.ProjectFile)); err != nil {
		t.Fatal(err)
	}
	if output, err := shErr(root, nil, bin, "dependency-sources"); err == nil {
		t.Fatalf("dependency export accepted an invalid local project: %s", output)
	}
}

func TestDependencySourcesExportNestedEditableOnce(t *testing.T) {
	bin := syspiBinary(t)
	root, parent := t.TempDir(), t.TempDir()
	write(t, parent, filepath.Join("child", project.ProjectFile), `{"name":"child","version":"1.0.0"}`)
	write(t, parent, filepath.Join("child", "Child.sysml"), "package Child;\n")
	write(t, parent, project.ProjectFile, `{"name":"parent","version":"1.0.0","usage":[{"resource":"./child"}]}`)
	// The child does not export its own lib/, so the parent still does.
	write(t, parent, filepath.Join("child", project.LibDir, "Kept.sysml"), "package Kept;\n")
	write(t, parent, "Parent.sysml", "package Parent;\n")
	write(t, root, project.ProjectFile, fmt.Sprintf(`{"name":"app","version":"1.0.0","usage":[{"resource":%q}]}`, filepath.ToSlash(parent)))
	sh(t, root, bin, "install")
	var sources []struct{ Path, Text string }
	if err := json.Unmarshal([]byte(sh(t, root, bin, "dependency-sources")), &sources); err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, source := range sources {
		got[source.Text]++
	}
	want := map[string]int{"package Child;\n": 1, "package Parent;\n": 1, "package Kept;\n": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sources = %v, want each model once: %v", sources, want)
	}
}

func TestDependencySourcesExportNestedEditableOnceInAnotherCase(t *testing.T) {
	bin := syspiBinary(t)
	root, parent := t.TempDir(), t.TempDir()
	write(t, parent, filepath.Join("child", project.ProjectFile), `{"name":"child","version":"1.0.0"}`)
	write(t, parent, filepath.Join("child", "Child.sysml"), "package Child;\n")
	if _, err := os.Stat(filepath.Join(parent, "CHILD")); err != nil {
		t.Skip("the filesystem is case-sensitive")
	}
	write(t, parent, project.ProjectFile, `{"name":"parent","version":"1.0.0","usage":[{"resource":"./CHILD"}]}`)
	write(t, root, project.ProjectFile, fmt.Sprintf(`{"name":"app","version":"1.0.0","usage":[{"resource":%q}]}`, filepath.ToSlash(parent)))
	sh(t, root, bin, "install")
	exported := sh(t, root, bin, "dependency-sources")
	if n := strings.Count(exported, "package Child;"); n != 1 {
		t.Fatalf("child model exported %d times: %s", n, exported)
	}
}

func TestExampleKPARs(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "kpar")
	for _, builder := range []string{"syspi", "sysand"} {
		for _, example := range []struct{ name, member, dependency string }{
			{"power", "Power.sysml", ""},
			{"drive", "Drive.sysml", "power"},
			{"vehicle", "Vehicle.sysml", "drive"},
		} {
			t.Run(builder+"/"+example.name, func(t *testing.T) {
				a, err := project.OpenArchive(filepath.Join(root, builder, example.name+"-1.0.0.kpar"))
				if err != nil {
					t.Fatal(err)
				}
				defer a.Close()
				if a.Project.Name != example.name || a.Project.Version != "1.0.0" || len(a.Meta.Checksum[example.member]) == 0 {
					t.Fatalf("wrong project metadata or missing model checksum: %+v", a.Project)
				}
				var want []string
				if example.dependency != "" {
					want = []string{"http://127.0.0.1:8765/" + builder + "/" + example.dependency + "-1.0.0.kpar"}
				}
				var got []string
				for _, usage := range a.Project.Usage {
					got = append(got, usage.Resource)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("usages = %v, want %v", got, want)
				}
				models, err := a.TextModels()
				if err != nil || len(models) != 1 || models[0].Name != example.member {
					t.Fatalf("read %s: %v, %v", example.member, models, err)
				}
				data := models[0].Data
				source, err := os.ReadFile(filepath.Join(root, "models", example.member))
				if err != nil {
					t.Fatal(err)
				}
				if strings.ReplaceAll(string(data), "\r\n", "\n") != strings.ReplaceAll(string(source), "\r\n", "\n") {
					t.Fatalf("archived source differs from %s", example.member)
				}
			})
		}
	}
}

func TestDependencySourceExport(t *testing.T) {
	bin := syspiBinary(t)
	root, local, served := t.TempDir(), t.TempDir(), t.TempDir()
	server := httptest.NewServer(http.FileServer(http.Dir(served)))
	defer server.Close()
	write(t, local, project.ProjectFile, `{"name":"local","version":"1.0.0"}`)
	write(t, local, "Local.sysml", "package Local;\n")
	write(t, local, "nested/Extra.kerml", "package Extra;\n")

	library := t.TempDir()
	write(t, library, project.ProjectFile, `{"name":"tools","version":"1.0.0"}`)
	write(t, library, project.MetaFile, sysmlBundleMeta)
	write(t, library, "Tools.sysml", "package Tools;\n")
	write(t, library, "nested/Support.kerml", "package Support;\n")
	sh(t, library, bin, "bundle", "-o", filepath.Join(served, "tools.kpar"), ".")
	data, err := os.ReadFile(filepath.Join(served, "tools.kpar"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, served, "mirror.kpar", string(data))

	wrapper := t.TempDir()
	write(t, wrapper, project.ProjectFile, fmt.Sprintf(`{"name":"suite","version":"1.0.0","usage":[{"resource":%q}]}`, server.URL+"/tools.kpar"))
	sh(t, wrapper, bin, "bundle", "-o", filepath.Join(served, "suite.kpar"), ".")
	sh(t, root, bin, "init", "-name", "demo")
	sh(t, root, bin, "add", server.URL+"/suite.kpar")
	sh(t, root, bin, "add", server.URL+"/mirror.kpar")
	sh(t, root, bin, "add", local)
	sh(t, root, bin, "verify")

	output := sh(t, root, bin, "dependency-sources")
	var sources []struct{ Path, Text string }
	if err := json.Unmarshal([]byte(output), &sources); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"Local.sysml": "package Local;\n", "Extra.kerml": "package Extra;\n",
		"Tools.sysml": "package Tools;\n", "Support.kerml": "package Support;\n",
	}
	for _, source := range sources {
		name := filepath.Base(source.Path)
		if text, ok := want[name]; !ok || source.Text != text {
			t.Fatalf("unexpected or duplicate source: %+v", source)
		}
		delete(want, name)
	}
	if len(want) != 0 {
		t.Fatalf("missing sources: %v", want)
	}
}

// The export touches no scratch storage and takes the flags of every project command.
func TestDependencySourcesReadInPlace(t *testing.T) {
	bin := syspiBinary(t)
	root, served, library := t.TempDir(), t.TempDir(), t.TempDir()
	server := httptest.NewServer(http.FileServer(http.Dir(served)))
	defer server.Close()
	write(t, library, project.ProjectFile, `{"name":"tools","version":"1.0.0"}`)
	write(t, library, project.MetaFile, sysmlBundleMeta)
	write(t, library, "Tools.sysml", "package Upper;\n")
	bundled := filepath.Join(t.TempDir(), "tools.kpar")
	sh(t, library, bin, "bundle", "-o", bundled, ".")
	// Two members that differ only by case, which one directory cannot hold everywhere.
	rezip(t, bundled, filepath.Join(served, "tools.kpar"), func(m map[string][]byte) {
		m["tools.sysml"] = []byte("package Lower;\n")
	})
	sh(t, root, bin, "init", "-name", "demo")
	sh(t, root, bin, "add", server.URL+"/tools.kpar")

	missing := filepath.Join(t.TempDir(), "missing")
	env := []string{"TMPDIR=" + missing, "TMP=" + missing, "TEMP=" + missing}
	output, err := shErr(root, env, bin, "dependency-sources", "-offline", "-q")
	if err != nil {
		t.Fatalf("dependency-sources -offline -q without a temporary directory: %v\n%s", err, output)
	}
	var sources []struct{ Path, Text string }
	if err := json.Unmarshal([]byte(output), &sources); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, source := range sources {
		got[filepath.Base(source.Path)] = source.Text
	}
	want := map[string]string{"Tools.sysml": "package Upper;\n", "tools.sysml": "package Lower;\n"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sources = %v, want %v", got, want)
	}
}
