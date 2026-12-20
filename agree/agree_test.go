package agree

// "here is the shape, the contract of what is on the boundary and people will care about when using the rns"

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// 「[Opus 5.5] sacredProto is the proto directory of the sacred-error go.mod names.」
func sacredProto(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "mod", "download", "-json", "github.com/teranos/sacred-error").Output()
	if err != nil {
		t.Fatalf("sacred-error was not downloaded: %v", err)
	}
	var module struct{ Dir string }
	if err := json.Unmarshal(out, &module); err != nil || module.Dir == "" {
		t.Fatalf("sacred-error has no directory: %v %s", err, out)
	}
	return filepath.Join(module.Dir, "proto")
}

func TestTheExamplesAreTheContract(t *testing.T) {
	compiler := protocompile.Compiler{Resolver: protocompile.WithStandardImports(&protocompile.SourceResolver{ImportPaths: []string{"../proto", sacredProto(t)}})}
	files, err := compiler.Compile(context.Background(), "rns/v1/activity.proto")
	if err != nil {
		t.Fatal(err)
	}
	messages := files[0].Messages()
	cases := map[string]bool{}
	for dir, shape := range map[string]protoreflect.MessageDescriptor{
		"asked": messages.ByName("Asked"), "heard": messages.ByName("Heard"), "answered": messages.ByName("Answered"),
	} {
		held, err := filepath.Glob(filepath.Join("../examples/rns", dir, "*.json"))
		if err != nil || len(held) == 0 {
			t.Fatalf("no example of %s was read: %v", dir, err)
		}
		for _, file := range held {
			name := strings.TrimSuffix(filepath.Base(file), ".json")
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := protojson.Unmarshal(b, dynamicpb.NewMessage(shape)); err != nil {
				t.Errorf("%s/%s is not %s of activity.proto: %v", dir, name, shape.Name(), err)
			}
			if dir != "answered" {
				cases[name] = true
				continue
			}
			asked, status, named := strings.Cut(name, ".")
			if code, err := strconv.Atoi(status); !named || err != nil || code < 200 || code > 599 {
				t.Errorf("answered/%s does not name the status it comes with, as <case>.<status>", name)
			}
			cases[asked] = cases[asked] || false
		}
	}
	for name := range cases {
		answered, _ := filepath.Glob(filepath.Join("../examples/rns/answered", name+".*.json"))
		if len(answered) != 1 {
			t.Errorf("%s is answered %d times, and is once", name, len(answered))
		}
		asked, _ := filepath.Glob(filepath.Join("../examples/rns/asked", name+".json"))
		heard, _ := filepath.Glob(filepath.Join("../examples/rns/heard", name+".json"))
		if len(asked)+len(heard) != 1 {
			t.Errorf("answered/%s answers no request, or more than one", name)
		}
	}
}
