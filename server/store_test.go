package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// fixture copia una APK de testdata a un temporal, porque Put mueve el fichero.
func fixture(t *testing.T, name string) string {
	t.Helper()
	src, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.CreateTemp(t.TempDir(), "*.apk")
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	return dst.Name()
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func mustPut(t *testing.T, s *Store, name, notes, desc string) App {
	t.Helper()
	a, err := s.Put(fixture(t, name), notes, desc)
	if err != nil {
		t.Fatalf("Put %s: %v", name, err)
	}
	return a
}

func TestPutAndList(t *testing.T) {
	s := newTestStore(t)
	a := mustPut(t, s, "phone-v1.apk", "", "")
	if a.ID != "com.example.demo-phone" || !a.HasIcon {
		t.Errorf("got %+v", a)
	}
	if l, _ := s.List("phone"); len(l) != 1 {
		t.Errorf("phone list = %d", len(l))
	}
	if l, _ := s.List("watch"); len(l) != 0 {
		t.Errorf("watch list = %d", len(l))
	}
}

func TestPhoneAndWatchCoexist(t *testing.T) {
	s := newTestStore(t)
	p := mustPut(t, s, "phone-v1.apk", "", "")
	w := mustPut(t, s, "watch-v1.apk", "", "")
	if l, _ := s.List(""); len(l) != 2 || p.ID == w.ID {
		t.Errorf("list = %d, ids %s %s", len(l), p.ID, w.ID)
	}
}

func TestRejectNotNewer(t *testing.T) {
	s := newTestStore(t)
	mustPut(t, s, "phone-v2.apk", "", "")
	if _, err := s.Put(fixture(t, "phone-v1.apk"), "", ""); !errors.Is(err, ErrNotNewer) {
		t.Errorf("err = %v", err)
	}
	if a, _ := s.Get("com.example.demo-phone"); a.VersionCode != 2 {
		t.Errorf("version = %d", a.VersionCode)
	}
}

func TestRejectOtherKey(t *testing.T) {
	s := newTestStore(t)
	mustPut(t, s, "phone-v1.apk", "", "")
	if _, err := s.Put(fixture(t, "phone-v2-otherkey.apk"), "", ""); !errors.Is(err, ErrCertMismatch) {
		t.Errorf("err = %v", err)
	}
	if a, _ := s.Get("com.example.demo-phone"); a.VersionCode != 1 {
		t.Errorf("version = %d", a.VersionCode)
	}
}

func TestUpgradeKeepsDescription(t *testing.T) {
	s := newTestStore(t)
	mustPut(t, s, "phone-v1.apk", "n1", "d")
	a := mustPut(t, s, "phone-v2.apk", "n2", "")
	if a.Description != "d" || a.Notes != "n2" {
		t.Errorf("got desc %q notes %q", a.Description, a.Notes)
	}
}

func TestUpdate(t *testing.T) {
	s := newTestStore(t)
	mustPut(t, s, "phone-v1.apk", "n", "d")
	desc := "nueva"
	a, err := s.Update("com.example.demo-phone", &desc, nil, nil)
	if err != nil || a.Description != "nueva" || a.Notes != "n" {
		t.Errorf("got %+v, %v", a, err)
	}
	if a, _ := s.Get("com.example.demo-phone"); a.Description != "nueva" {
		t.Errorf("not persisted: %q", a.Description)
	}
}

func TestDeleteAllowsNewKey(t *testing.T) {
	s := newTestStore(t)
	mustPut(t, s, "phone-v1.apk", "", "")
	if err := s.Delete("com.example.demo-phone"); err != nil {
		t.Fatal(err)
	}
	mustPut(t, s, "phone-v2-otherkey.apk", "", "")
}

func TestBadIDs(t *testing.T) {
	s := newTestStore(t)
	mustPut(t, s, "phone-v1.apk", "", "")
	for _, id := range []string{"../x-phone", "a/b-phone", `a\b-phone`, "com.example.demo", "", "..-phone"} {
		if _, err := s.Get(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%q) = %v", id, err)
		}
		if err := s.Delete(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Delete(%q) = %v", id, err)
		}
		if _, err := s.APKPath(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("APKPath(%q) = %v", id, err)
		}
	}
}

func TestFailedPutKeepsOld(t *testing.T) {
	s := newTestStore(t)
	mustPut(t, s, "phone-v1.apk", "", "")
	if _, err := s.Put(fixture(t, "not-an-apk.apk"), "", ""); !errors.Is(err, ErrInvalidAPK) {
		t.Errorf("err = %v", err)
	}
	p, err := s.APKPath("com.example.demo-phone")
	if err != nil {
		t.Fatal(err)
	}
	if m, _, err := ParseAPK(p); err != nil || m.VersionCode != 1 {
		t.Errorf("stored apk broken: %+v %v", m, err)
	}
}

func TestConcurrentPuts(t *testing.T) {
	s := newTestStore(t)
	a, b := fixture(t, "phone-v2.apk"), fixture(t, "phone-v2.apk")
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, f := range []string{a, b} {
		wg.Add(1)
		go func() { defer wg.Done(); _, errs[i] = s.Put(f, "", "") }()
	}
	wg.Wait()
	ok, notNewer := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrNotNewer):
			notNewer++
		}
	}
	if ok != 1 || notNewer != 1 {
		t.Errorf("errs = %v", errs)
	}
	if got, err := s.Get("com.example.demo-phone"); err != nil || got.VersionCode != 2 {
		t.Errorf("got %+v %v", got, err)
	}
}

func TestIconPath(t *testing.T) {
	s := newTestStore(t)
	mustPut(t, s, "noicon-v1.apk", "", "")
	if _, ok, err := s.IconPath("com.example.noicon-phone"); err != nil || ok {
		t.Errorf("ok=%v err=%v", ok, err)
	}
}

func TestRecoversInterruptedReplace(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewStore(dir)
	mustPut(t, s, "phone-v1.apk", "", "")
	// Simula un corte entre los dos renombrados de replaceDir.
	apps := filepath.Join(dir, "apps")
	if err := os.Rename(filepath.Join(apps, "com.example.demo-phone"), filepath.Join(apps, ".old-com.example.demo-phone")); err != nil {
		t.Fatal(err)
	}
	s, _ = NewStore(dir)
	if a, err := s.Get("com.example.demo-phone"); err != nil || a.VersionCode != 1 {
		t.Errorf("app lost after restart: %+v %v", a, err)
	}
}

func TestBetaChannel(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.PutBeta(fixture(t, "phone-v2.apk"), "beta"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("beta sin estable: %v", err)
	}
	mustPut(t, s, "phone-v1.apk", "estable", "")
	if _, err := s.PutBeta(fixture(t, "phone-v1.apk"), ""); !errors.Is(err, ErrNotNewer) {
		t.Fatalf("beta no más nueva: %v", err)
	}
	if _, err := s.PutBeta(fixture(t, "phone-v2-otherkey.apk"), ""); !errors.Is(err, ErrCertMismatch) {
		t.Fatalf("beta con otra clave: %v", err)
	}
	a, err := s.PutBeta(fixture(t, "phone-v2.apk"), "probando")
	if err != nil {
		t.Fatal(err)
	}
	if a.VersionCode != 1 || a.Beta == nil || a.Beta.VersionCode != 2 || a.Beta.MinSDK != 30 || a.Beta.Notes != "probando" {
		t.Fatalf("app = %+v beta = %+v", a, a.Beta)
	}
	if _, path, err := s.BetaAPKPath(a.ID); err != nil || !sameFile(t, path, "phone-v2.apk") {
		t.Fatalf("beta apk: %v", err)
	}
	// se publica como estable: la beta desaparece y la v1 pasa al historial
	a, err = s.PromoteBeta(a.ID)
	if err != nil || a.VersionCode != 2 || a.Beta != nil || a.Notes != "probando" || len(a.Versions) != 1 {
		t.Fatalf("promote: %v %+v", err, a)
	}
	if _, _, err := s.BetaAPKPath(a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("beta tras promote: %v", err)
	}
}

func TestStableSupersedesBetaAndDeleteBeta(t *testing.T) {
	s := newTestStore(t)
	mustPut(t, s, "phone-v1.apk", "", "")
	if _, err := s.PutBeta(fixture(t, "phone-v2.apk"), ""); err != nil {
		t.Fatal(err)
	}
	a, err := s.DeleteBeta("com.example.demo-phone")
	if err != nil || a.Beta != nil {
		t.Fatalf("delete beta: %v %+v", err, a.Beta)
	}
	if _, err := s.DeleteBeta(a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete beta dos veces: %v", err)
	}
	s.PutBeta(fixture(t, "phone-v2.apk"), "")
	if a := mustPut(t, s, "phone-v2.apk", "", ""); a.Beta != nil { // la estable alcanza a la beta
		t.Fatalf("beta sobrevive a una estable igual: %+v", a.Beta)
	}
}

func TestBetaReplacementAndStableInteraction(t *testing.T) {
	t.Run("nueva beta reemplaza beta anterior sin pasarla a Versions", func(t *testing.T) {
		s := newTestStore(t)
		v1 := xmlIPA(t, "com.example.ios", "1.0", "1", nil)
		v2 := xmlIPA(t, "com.example.ios", "2.0", "2", nil)
		v2Again := xmlIPA(t, "com.example.ios", "2.0", "2", nil)
		v2AfterV3 := xmlIPA(t, "com.example.ios", "2.0", "2", nil)
		v3 := xmlIPA(t, "com.example.ios", "3.0", "3", nil)
		v3Bytes, err := os.ReadFile(v3)
		if err != nil {
			t.Fatal(err)
		}

		a, err := s.Put(v1, "estable v1", "")
		if err != nil {
			t.Fatalf("Put v1: %v", err)
		}
		if _, err := s.PutBeta(v2, "beta v2"); err != nil {
			t.Fatalf("PutBeta v2: %v", err)
		}
		if _, err := s.PutBeta(v2Again, "beta v2 repetida"); !errors.Is(err, ErrNotNewer) {
			t.Fatalf("PutBeta v2 repetida: %v", err)
		}

		a, err = s.PutBeta(v3, "beta v3")
		if err != nil {
			t.Fatalf("PutBeta v3: %v", err)
		}
		if a.VersionCode != 1 || a.Notes != "estable v1" {
			t.Errorf("estable alterada tras beta v3: %+v", a)
		}
		if a.Beta == nil || a.Beta.VersionCode != 3 || a.Beta.Notes != "beta v3" {
			t.Errorf("beta tras v3: %+v", a.Beta)
		}
		if len(a.Versions) != 0 {
			t.Errorf("v2 no debe entrar en Versions: %+v", a.Versions)
		}
		if _, err := s.PutBeta(v2AfterV3, "beta v2 tras v3"); !errors.Is(err, ErrNotNewer) {
			t.Errorf("PutBeta v2 tras v3: %v", err)
		}

		persisted, err := s.Get(a.ID)
		if err != nil {
			t.Fatal(err)
		}
		if persisted.VersionCode != 1 || persisted.Beta == nil || persisted.Beta.VersionCode != 3 || len(persisted.Versions) != 0 {
			t.Errorf("estado persistido inesperado: %+v (beta=%+v)", persisted, persisted.Beta)
		}
		_, betaPath, err := s.BetaAPKPath(a.ID)
		if err != nil {
			t.Fatalf("BetaAPKPath: %v", err)
		}
		gotBytes, err := os.ReadFile(betaPath)
		if err != nil || string(gotBytes) != string(v3Bytes) {
			t.Errorf("beta.apk no corresponde a v3 (err=%v, len=%d vs %d)", err, len(gotBytes), len(v3Bytes))
		}
	})

	t.Run("estable v2 conserva beta v3 y su beta.apk", func(t *testing.T) {
		s := newTestStore(t)
		v1 := xmlIPA(t, "com.example.ios", "1.0", "1", nil)
		v2 := xmlIPA(t, "com.example.ios", "2.0", "2", nil)
		v3 := xmlIPA(t, "com.example.ios", "3.0", "3", nil)
		v3Bytes, err := os.ReadFile(v3)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := s.Put(v1, "estable v1", ""); err != nil {
			t.Fatalf("Put v1: %v", err)
		}
		if _, err := s.PutBeta(v3, "beta v3"); err != nil {
			t.Fatalf("PutBeta v3: %v", err)
		}
		a, err := s.Put(v2, "estable v2", "")
		if err != nil {
			t.Fatalf("Put v2: %v", err)
		}
		if a.VersionCode != 2 || a.Beta == nil || a.Beta.VersionCode != 3 || a.Beta.Notes != "beta v3" {
			t.Fatalf("beta v3 no conservada tras estable v2: %+v (beta=%+v)", a, a.Beta)
		}
		_, betaPath, err := s.BetaAPKPath(a.ID)
		if err != nil {
			t.Fatalf("BetaAPKPath tras estable v2: %v", err)
		}
		gotBytes, err := os.ReadFile(betaPath)
		if err != nil || string(gotBytes) != string(v3Bytes) {
			t.Errorf("beta.apk v3 alterado tras estable v2: err=%v len=%d vs %d", err, len(gotBytes), len(v3Bytes))
		}
	})

	t.Run("estable v3 elimina beta v2 y su beta.apk", func(t *testing.T) {
		s := newTestStore(t)
		v1 := xmlIPA(t, "com.example.ios", "1.0", "1", nil)
		v2 := xmlIPA(t, "com.example.ios", "2.0", "2", nil)
		v3 := xmlIPA(t, "com.example.ios", "3.0", "3", nil)

		if _, err := s.Put(v1, "estable v1", ""); err != nil {
			t.Fatalf("Put v1: %v", err)
		}
		if _, err := s.PutBeta(v2, "beta v2"); err != nil {
			t.Fatalf("PutBeta v2: %v", err)
		}
		a, err := s.Put(v3, "estable v3", "")
		if err != nil {
			t.Fatalf("Put v3: %v", err)
		}
		if a.VersionCode != 3 || a.Beta != nil {
			t.Fatalf("beta v2 debería haberse eliminado: %+v", a)
		}
		if _, _, err := s.BetaAPKPath(a.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("BetaAPKPath tras estable v3: %v", err)
		}
		if _, err := os.Stat(filepath.Join(s.apps, a.ID, "beta.apk")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("beta.apk sigue en disco tras estable v3: %v", err)
		}
	})
}

func sameFile(t *testing.T, path, fixtureName string) bool {
	t.Helper()
	a, _ := os.ReadFile(path)
	b, _ := os.ReadFile(filepath.Join("testdata", fixtureName))
	return len(a) > 0 && string(a) == string(b)
}
// El registro de dispositivos es público: con el cupo lleno, el nuevo desplaza al visto hace más tiempo.
func TestDevicesAreCapped(t *testing.T) {
	s := newTestStore(t)
	base := time.Now().UTC().Add(-time.Hour)
	for i := range maxDevices {
		s.devices[fmt.Sprintf("dev-%d", i)] = base.Add(time.Duration(i) * time.Second)
	}
	s.SeenDevice("nuevo")
	got := map[string]bool{}
	for _, d := range s.Devices() {
		got[d.Device] = true
	}
	if len(got) != maxDevices || !got["nuevo"] || got["dev-0"] || !got["dev-1"] {
		t.Fatalf("%d dispositivos, nuevo=%v dev-0=%v dev-1=%v", len(got), got["nuevo"], got["dev-0"], got["dev-1"])
	}

	// Un devices.json con más de la cuenta (versiones anteriores) se recorta al arrancar.
	many := map[string]time.Time{}
	for i := range maxDevices + 50 {
		many[fmt.Sprintf("dev-%d", i)] = base.Add(time.Duration(i) * time.Second)
	}
	data, _ := json.Marshal(many)
	if err := os.WriteFile(filepath.Join(s.root, "devices.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	s2, err := NewStore(s.root)
	if err != nil {
		t.Fatal(err)
	}
	ds := s2.Devices()
	if len(ds) != maxDevices || ds[len(ds)-1].Device != "dev-50" {
		t.Errorf("%d dispositivos tras recargar, el más viejo %q", len(ds), ds[len(ds)-1].Device)
	}
}
