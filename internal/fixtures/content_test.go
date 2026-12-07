package fixtures_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func decode(t *testing.T, s string) snapshot.Object {
	t.Helper()
	var o snapshot.Object
	if err := json.Unmarshal([]byte(s), &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestWithoutContentDropsWhatAFixtureDropsAndLeavesTheOriginalAlone(t *testing.T) {
	in := decode(t, `{"metadata":{"name":"vm","managedFields":[{"manager":"x"}],"generateName":"g-"},
	 "spec":{"template":{"spec":{
	  "accessCredentials":[{"sshPublicKey":{"source":{"secret":{"secretName":"keys"}}}}],
	  "volumes":[{"name":"a","cloudInitNoCloud":{"userData":"SECRET-A","networkData":"SECRET-B","userDataSecretRef":{"name":"s"}}},
	             {"name":"b","cloudInitConfigDrive":{"userDataBase64":"SECRET-C"}},
	             {"name":"c","sysprep":{"configMap":{"name":"unattend"}}},
	             {"name":"d","dataVolume":{"name":"keep-me"}}]}}}}`)
	before, _ := json.Marshal(in)
	out := fixtures.WithoutContent(in)
	got, _ := json.Marshal(out)
	for _, gone := range []string{"SECRET-A", "SECRET-B", "SECRET-C", "userDataSecretRef", "accessCredentials", "managedFields", "generateName", "unattend", "secretName"} {
		if strings.Contains(string(got), gone) {
			t.Errorf("%q survived: %s", gone, got)
		}
	}
	for _, kept := range []string{"cloudInitNoCloud", "cloudInitConfigDrive", "sysprep", "keep-me", `"name":"vm"`} {
		if !strings.Contains(string(got), kept) {
			t.Errorf("%q was lost: %s", kept, got)
		}
	}
	if after, _ := json.Marshal(in); string(after) != string(before) {
		t.Errorf("the original was changed")
	}
}

func TestWithoutContentDropsConfigMapDataSecretDataAndEnvironments(t *testing.T) {
	cm := fixtures.WithoutContent(decode(t, `{"kind":"ConfigMap","metadata":{"name":"c"},"data":{"k":"SECRET-D"},"binaryData":{"b":"SECRET-E"}}`))
	sec := fixtures.WithoutContent(decode(t, `{"kind":"Secret","metadata":{"name":"s"},"data":{"k":"SECRET-F"},"stringData":{"k":"SECRET-G"}}`))
	pod := fixtures.WithoutContent(decode(t, `{"kind":"Pod","spec":{"containers":[{"name":"c","env":[{"name":"T","value":"SECRET-H"}],"envFrom":[{"secretRef":{"name":"x"}}]}],"initContainers":[{"env":[{"value":"SECRET-I"}]}]}}`))
	for _, o := range []snapshot.Object{cm, sec, pod} {
		b, _ := json.Marshal(o)
		if strings.Contains(string(b), "SECRET-") {
			t.Errorf("%s", b)
		}
	}
	if cm.Str("metadata", "name") != "c" || sec.Str("metadata", "name") != "s" {
		t.Errorf("the names were lost")
	}
}

func TestWithoutContentLeavesAnOrdinaryObjectsDataFieldAlone(t *testing.T) {
	o := fixtures.WithoutContent(decode(t, `{"kind":"DataVolume","metadata":{"name":"d"},"status":{"data":"keep"}}`))
	if o.Str("status", "data") != "keep" {
		t.Errorf("%v", o)
	}
}
