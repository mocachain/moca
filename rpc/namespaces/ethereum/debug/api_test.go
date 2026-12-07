package debug

import (
	"reflect"
	"sort"
	"testing"
)

// exportedMethods lists the methods the JSON-RPC server would register for a service.
func exportedMethods(v interface{}) []string {
	t := reflect.TypeOf(v)
	names := make([]string, 0, t.NumMethod())
	for i := 0; i < t.NumMethod(); i++ {
		names = append(names, t.Method(i).Name)
	}
	sort.Strings(names)
	return names
}

func TestNamespaceMethodSets(t *testing.T) {
	debugWant := []string{
		"GetBlockRlp", "GetHeaderRlp", "IntermediateRoots", "PrintBlock", "SeedHash",
		"TraceBlockByHash", "TraceBlockByNumber", "TraceCall", "TraceTransaction",
	}
	profileWant := []string{
		"BlockProfile", "CpuProfile", "FreeOSMemory", "GcStats", "GoTrace", "MemStats",
		"MutexProfile", "SetBlockProfileRate", "SetGCPercent", "SetMutexProfileFraction",
		"Stacks", "StartCPUProfile", "StartGoTrace", "StopCPUProfile", "StopGoTrace",
		"WriteBlockProfile", "WriteMemProfile", "WriteMutexProfile",
	}
	sort.Strings(debugWant)
	sort.Strings(profileWant)

	if got := exportedMethods(&API{}); !reflect.DeepEqual(got, debugWant) {
		t.Fatalf("debug namespace methods\n got: %v\nwant: %v", got, debugWant)
	}
	if got := exportedMethods(&ProfileAPI{}); !reflect.DeepEqual(got, profileWant) {
		t.Fatalf("profile namespace methods\n got: %v\nwant: %v", got, profileWant)
	}
}
