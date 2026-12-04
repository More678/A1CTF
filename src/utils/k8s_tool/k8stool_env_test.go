package k8stool

import (
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
)

func TestBuildContainerEnv(t *testing.T) {
	custom := []corev1.EnvVar{
		{Name: "FLAG", Value: "$(A1CTF_FLAG)"},
		{Name: "A1CTF_FLAG", Value: "fake"},
		{Name: "A1CTF_FLAG_PART1", Value: "fake"},
		{Name: "PART", Value: "$(A1CTF_FLAG_PART1)"},
	}
	got := buildContainerEnv(custom, "flag{real}", [][2]string{{"A1CTF_FLAG_PART1", "flag{p1}"}})
	want := []corev1.EnvVar{
		{Name: "A1CTF_FLAG", Value: "flag{real}"},
		{Name: "A1CTF_FLAG_PART1", Value: "flag{p1}"},
		{Name: "FLAG", Value: "$(A1CTF_FLAG)"},
		{Name: "PART", Value: "$(A1CTF_FLAG_PART1)"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
