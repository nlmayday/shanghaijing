package protocontract

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	_ "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

var update = flag.Bool("update", false, "rewrite proto/shj/v1/published.txt from the current descriptors")

const (
	protoDir   = "../../../../proto/shj/v1"
	ledgerFile = protoDir + "/published.txt"
	pkgPrefix  = "shj/v1/"
)

// ledgerHeader explains the file to whoever opens it.
const ledgerHeader = `# 已发布的协议字段与枚举值台账（proto/shj/v1/README.md“演进”）。
# 由 server/internal/gen/protocontract 的 TestPublishedLedger 读取：这里每一行在当前
# 描述符里必须原样存在（编号、名字、类型、标签、所属 oneof 都不变）；删掉的字段
# 必须同时以 reserved 封住编号与名字。合同任务发布新消息后用 -update 追加，不手改。
# F <消息> <编号> <字段名> <标签> <类型> <oneof 或 ->
# E <枚举> <编号> <值名>
# T <顶层消息或枚举> <声明它的文件>：类型所在文件（DEC-2026-118②）。F、E 行只增不删；
# T 行不涉及线上格式，类型换文件后 -update 改写它的 T 行，换文件在评审里可见。
`

// shjFiles returns every registered file of package shj.v1, sorted by path.
func shjFiles() []protoreflect.FileDescriptor {
	var files []protoreflect.FileDescriptor
	protoregistry.GlobalFiles.RangeFilesByPackage("shj.v1", func(fd protoreflect.FileDescriptor) bool {
		files = append(files, fd)
		return true
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Path() < files[j].Path() })
	return files
}

func fieldLine(fd protoreflect.FieldDescriptor) string {
	typ := fd.Kind().String()
	switch fd.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		typ = string(fd.Message().FullName())
	case protoreflect.EnumKind:
		typ = string(fd.Enum().FullName())
	}
	if fd.IsMap() {
		typ = "map<" + fieldLine(fd.MapKey()) + "," + fieldLine(fd.MapValue()) + ">"
	}
	oneof := "-"
	if od := fd.ContainingOneof(); od != nil && !od.IsSynthetic() {
		oneof = string(od.Name())
	}
	return fmt.Sprintf("F %s %d %s %s %s %s", fd.ContainingMessage().FullName(), fd.Number(),
		fd.Name(), fd.Cardinality(), typ, oneof)
}

func collectMessage(md protoreflect.MessageDescriptor, out *[]string) {
	if md.IsMapEntry() {
		return
	}
	for i := 0; i < md.Fields().Len(); i++ {
		*out = append(*out, fieldLine(md.Fields().Get(i)))
	}
	for i := 0; i < md.Enums().Len(); i++ {
		collectEnum(md.Enums().Get(i), out)
	}
	for i := 0; i < md.Messages().Len(); i++ {
		collectMessage(md.Messages().Get(i), out)
	}
}

func collectEnum(ed protoreflect.EnumDescriptor, out *[]string) {
	for i := 0; i < ed.Values().Len(); i++ {
		v := ed.Values().Get(i)
		*out = append(*out, fmt.Sprintf("E %s %d %s", ed.FullName(), v.Number(), v.Name()))
	}
}

// typeLines lists the declaring file of every top-level message and enum
// ("T <type> <file>"). Unlike F and E lines they are not append-only: a type
// may move between files of the package without any wire change, and -update
// rewrites its T line so the move shows up in review (DEC-2026-118②).
func typeLines() []string {
	var out []string
	for _, fd := range shjFiles() {
		file := strings.TrimPrefix(fd.Path(), pkgPrefix)
		for i := 0; i < fd.Messages().Len(); i++ {
			out = append(out, fmt.Sprintf("T %s %s", fd.Messages().Get(i).FullName(), file))
		}
		for i := 0; i < fd.Enums().Len(); i++ {
			out = append(out, fmt.Sprintf("T %s %s", fd.Enums().Get(i).FullName(), file))
		}
	}
	return out
}

func isTypeLine(l string) bool { return strings.HasPrefix(l, "T ") }

// currentLedger lists every field and enum value of package shj.v1.
func currentLedger() []string {
	var out []string
	for _, fd := range shjFiles() {
		for i := 0; i < fd.Messages().Len(); i++ {
			collectMessage(fd.Messages().Get(i), &out)
		}
		for i := 0; i < fd.Enums().Len(); i++ {
			collectEnum(fd.Enums().Get(i), &out)
		}
	}
	out = append(out, typeLines()...)
	sort.Strings(out)
	return out
}

func readLedger(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(ledgerFile)
	if err != nil {
		t.Fatalf("read ledger %s: %v", ledgerFile, err)
	}
	return parseLedger(raw)
}

func readLedgerIfExists() []string {
	raw, err := os.ReadFile(ledgerFile)
	if err != nil {
		return nil
	}
	return parseLedger(raw)
}

// mergeLedger keeps every published F and E line and adds the current ones;
// T lines come from current only (see typeLines).
func mergeLedger(published, current []string) []string {
	seen := make(map[string]bool, len(published)+len(current))
	var out []string
	for _, l := range append(append([]string{}, published...), current...) {
		if isTypeLine(l) && !slices.Contains(current, l) {
			continue
		}
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	sort.Strings(out)
	return out
}

func parseLedger(raw []byte) []string {
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}

// retired reports whether a ledger line that no longer exists is sealed by reserved.
func retired(line string) bool {
	parts := strings.Fields(line)
	if len(parts) < 4 {
		return false
	}
	var num protoreflect.FieldNumber
	if _, err := fmt.Sscan(parts[2], &num); err != nil {
		return false
	}
	name := protoreflect.Name(parts[3])
	d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(parts[1]))
	if err != nil {
		return false
	}
	switch parts[0] {
	case "F":
		md, ok := d.(protoreflect.MessageDescriptor)
		return ok && md.ReservedRanges().Has(num) && md.ReservedNames().Has(name)
	case "E":
		ed, ok := d.(protoreflect.EnumDescriptor)
		return ok && ed.ReservedRanges().Has(protoreflect.EnumNumber(num)) && ed.ReservedNames().Has(name)
	}
	return false
}

func TestPublishedLedger(t *testing.T) {
	current := currentLedger()
	if *update {
		// Append-only: keep every line already published, add the new ones.
		merged := mergeLedger(readLedgerIfExists(), current)
		body := ledgerHeader + strings.Join(merged, "\n") + "\n"
		if err := os.WriteFile(ledgerFile, []byte(body), 0o644); err != nil {
			t.Fatalf("write ledger: %v", err)
		}
		t.Logf("ledger rewritten: %d lines", len(merged))
		return
	}
	have := make(map[string]bool, len(current))
	for _, l := range current {
		have[l] = true
	}
	published := readLedger(t)
	if len(published) == 0 {
		t.Fatal("published ledger is empty")
	}
	for _, l := range published {
		if isTypeLine(l) {
			continue // TestTypeFilesLedger
		}
		if !have[l] && !retired(l) {
			t.Errorf("published element changed or removed without reserved: %q", l)
		}
	}
}

// TestLedgerCoversCurrent makes sure a contract task that adds messages also
// records them as published, so the next phase cannot silently renumber them.
func TestLedgerCoversCurrent(t *testing.T) {
	published := make(map[string]bool)
	for _, l := range readLedger(t) {
		published[l] = true
	}
	for _, l := range currentLedger() {
		if !published[l] {
			t.Errorf("element missing from published.txt (run -update after the contract task): %q", l)
		}
	}
}

func TestLedgerPathResolves(t *testing.T) {
	abs, err := filepath.Abs(ledgerFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Fatalf("ledger not found at %s: %v", abs, err)
	}
}
