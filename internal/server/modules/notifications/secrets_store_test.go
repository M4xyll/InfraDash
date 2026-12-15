package notifications

import (
	"crypto/rand"
	"reflect"
	"testing"

	"github.com/infradash/infradash/internal/server/secrets"
)

func TestMergeSecrets(t *testing.T) {
	cur := map[string]string{"url": "https://a.example/x", "signing_secret": "0123456789abcdef"}
	got := mergeSecrets(cur, map[string]string{"url": "  https://b.example/y  "})
	want := map[string]string{"url": "https://b.example/y", "signing_secret": "0123456789abcdef"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("replace one key: got %v", got)
	}
	if cur["url"] != "https://a.example/x" {
		t.Fatal("mergeSecrets must not modify its input")
	}
	got = mergeSecrets(cur, map[string]string{"signing_secret": ""})
	if !reflect.DeepEqual(got, map[string]string{"url": "https://a.example/x"}) {
		t.Fatalf("clear: got %v", got)
	}
	got = mergeSecrets(cur, nil)
	if !reflect.DeepEqual(got, cur) {
		t.Fatalf("absent secrets keep everything: got %v", got)
	}
	if got := mergeSecrets(nil, map[string]string{"a": " "}); len(got) != 0 {
		t.Fatalf("blank values are never stored: %v", got)
	}
}

func TestSecretFieldsSetAndChanges(t *testing.T) {
	if got := secretFieldsSet(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil map must give [], got %#v", got)
	}
	got := secretFieldsSet(map[string]string{"url": "x", "signing_secret": "y", "empty": ""})
	if !reflect.DeepEqual(got, []string{"signing_secret", "url"}) {
		t.Fatalf("got %v", got)
	}
	changed := changedSecretKeys(
		map[string]string{"url": "a", "signing_secret": "s"},
		map[string]string{"url": "b", "bot_token": "t"})
	if !reflect.DeepEqual(changed, []string{"bot_token", "signing_secret", "url"}) {
		t.Fatalf("changed %v", changed)
	}
}

func TestSealOpenSecretsBindsChannel(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	box, err := secrets.NewBox(key)
	if err != nil {
		t.Fatal(err)
	}
	in := map[string]string{"bot_token": validBotToken}
	enc, err := sealSecrets(box, "chan-a", in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := openSecrets(box, "chan-a", enc)
	if err != nil || !reflect.DeepEqual(out, in) {
		t.Fatalf("round trip: %v %v", out, err)
	}
	if _, err := openSecrets(box, "chan-b", enc); err == nil {
		t.Fatal("ciphertext copied to another channel must not decrypt")
	}
	if enc, _ := sealSecrets(box, "chan-a", map[string]string{}); enc != nil {
		t.Fatal("empty secrets must be stored as NULL")
	}
	if out, err := openSecrets(box, "chan-a", nil); err != nil || len(out) != 0 {
		t.Fatalf("NULL secrets: %v %v", out, err)
	}
}
