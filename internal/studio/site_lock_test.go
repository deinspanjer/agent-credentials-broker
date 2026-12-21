//go:build studio

package studio

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func otherStudio(t *testing.T, store string) *toolFixture {
	t.Helper()
	f := &toolFixture{t: t, clone: makeClone(t), store: store, p: cleanPage(), value: "Fixture-Login"}
	f.r = routerWithOpener(t, f.clone, f.store, f.rec.open)
	f.site("example.org")
	return f
}

func TestTwoStudiosOnOneSite(t *testing.T) {
	first := newTools(t)
	first.call("page.capture", nil) // Create the store and keep the first window open.
	second := otherStudio(t, first.store)
	before := cloneContents(t, first.store)
	reply := result[struct{ OpenElsewhere *struct{ Checkout string } }](t, second.call("work", nil))
	if reply.OpenElsewhere == nil || reply.OpenElsewhere.Checkout != first.clone {
		t.Fatalf("work did not name the first checkout: %+v", reply.OpenElsewhere)
	}
	const refusal = "This site is open in another studio. Go back to Home there, or quit it, first."
	assertRefusal(t, second.call("draft.start", map[string]any{"name": "fixture-draft"}), refusal)
	assertRefusal(t, second.call("page.capture", nil), refusal)
	result[listed](t, second.take("fixturelogin", "login"))
	if got := cloneContents(t, first.store); !reflect.DeepEqual(got, before) {
		t.Error("a refusal wrote files into the store")
	}
}

func TestTheSecondStudioTakesOver(t *testing.T) {
	first := newTools(t)
	result[any](t, first.call("page.capture", nil))
	second := otherStudio(t, first.store)
	assertRefusal(t, second.call("page.capture", nil), string(errOpenElsewhere))
	assertOpened(t, first.call("work.close", nil))
	got := result[struct{ Capture capture }](t, second.call("page.capture", nil))
	if got.Capture.Number != 2 {
		t.Fatalf("second studio did not continue the flow: %+v", got)
	}
}

func TestFirstWriteRefreshesThePanelWhenAnotherStudioWon(t *testing.T) {
	first := newTools(t)
	second := otherStudio(t, first.store)
	var changes int
	first.rec.window.onPanelChange = func() { changes++ }
	result[any](t, second.call("page.capture", nil))
	assertRefusal(t, first.call("page.capture", nil), string(errOpenElsewhere))
	if changes != 1 {
		t.Fatalf("expected one panel refresh after discovering the other studio, got %d", changes)
	}
}

func TestAReplacedStoreRequiresANewSiteLock(t *testing.T) {
	first := newTools(t)
	result[any](t, first.call("page.capture", nil))
	if err := os.Rename(first.store, first.store+"-old"); err != nil {
		t.Fatal(err)
	}
	second := otherStudio(t, first.store)
	result[any](t, second.call("page.capture", nil))
	before := cloneContents(t, first.store)
	assertRefusal(t, first.call("page.capture", nil), string(errSiteLockChanged))
	if !reflect.DeepEqual(before, cloneContents(t, first.store)) {
		t.Fatal("the first studio wrote to the replacement store without its lock")
	}
}

func TestClosingKeepsTheLockThroughAnAdmittedWrite(t *testing.T) {
	first := newTools(t)
	result[any](t, first.call("page.capture", nil))
	second := otherStudio(t, first.store)
	begin := make(chan func([]byte, bool), 1)
	first.rec.window.run = func(_ []byte, done func([]byte, bool)) { begin <- done }
	resultChannel := make(chan studioReply, 1)
	go func() { resultChannel <- first.call("page.capture", nil) }()
	var finish func([]byte, bool)
	select {
	case finish = <-begin:
	case <-time.After(5 * time.Second):
		t.Fatal("capture did not reach the page")
	}
	assertOpened(t, first.call("work.close", nil))
	blocked := second.call("page.capture", nil)
	finish(nil, false)
	assertRefusal(t, <-resultChannel, string(errPageChanged))
	assertRefusal(t, blocked, string(errOpenElsewhere))
	result[any](t, second.call("page.capture", nil))
}

func TestALockEndsWithItsProcess(t *testing.T) {
	if os.Getenv("STUDIO_LOCK_HELPER") == "1" {
		w := &workWindows{clone: os.Getenv("STUDIO_LOCK_CLONE"), store: os.Getenv("GUIDE_STUDIO_STATE")}
		file, _, err := w.lockSite("example.org", true)
		if err != nil || file == nil {
			t.Fatalf("lock: %v", err)
		}
		defer file.Close()
		fmt.Println("held")
		_, _ = os.Stdin.Read(make([]byte, 1))
		return
	}
	clone, store := makeClone(t), filepath.Join(t.TempDir(), "store")
	command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestALockEndsWithItsProcess$")
	command.Env = []string{"STUDIO_LOCK_HELPER=1", "STUDIO_LOCK_CLONE=" + clone, "GUIDE_STUDIO_STATE=" + store}
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	out, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if command.ProcessState == nil {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	})
	if state, err := bufio.NewReader(out).ReadString('\n'); err != nil || state != "held\n" {
		t.Fatalf("helper lock: %q, %v", state, err)
	}
	second := otherStudio(t, store)
	assertRefusal(t, second.call("page.capture", nil), string(errOpenElsewhere))
	if err := command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = command.Wait()
	result[any](t, second.call("page.capture", nil))
}

func TestTheLockListsNoSite(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	if err := os.Mkdir(store, 0700); err != nil {
		t.Fatal(err)
	}
	f := otherStudio(t, store)
	info, err := os.Stat(filepath.Join(store, "sites", "example.org", "open"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("site lock: %v, %v", info, err)
	}
	if got := result[state](t, f.call("state", nil)); len(got.Sites) != 0 {
		t.Fatalf("a lock alone listed a site: %v", got.Sites)
	}
}

func TestOpeningCreatesNoStore(t *testing.T) {
	f := newTools(t)
	if _, err := os.Stat(filepath.Join(f.store, "sites")); !os.IsNotExist(err) {
		t.Fatalf("exploring created store data: %v", err)
	}
}
