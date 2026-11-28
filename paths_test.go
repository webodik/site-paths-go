package sitepaths

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// vectors reads one of the lists every implementation is held to.
func vectors(t *testing.T, name string, into any) {
	t.Helper()
	listed, err := os.ReadFile("testdata/vectors/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(listed, into); err != nil {
		t.Fatal(err)
	}
}

type wallList struct {
	Deepest int `json:"deepest"`
	Parts   []struct {
		Under string   `json:"under"`
		Kept  []string `json:"kept"`
		Left  []string `json:"left"`
	} `json:"parts"`
}

func TestEverySpellingInTheListEveryImplementationIsHeldToReadsAsTheListSays(t *testing.T) {
	var listed struct {
		Groups []struct {
			Why   string      `json:"why"`
			Cases [][2]string `json:"cases"`
		} `json:"groups"`
	}
	vectors(t, "plain.json", &listed)
	held := 0
	for _, group := range listed.Groups {
		for _, spelled := range group.Cases {
			if read := Plain(spelled[0]); read != spelled[1] {
				t.Errorf("%q reads %q, and the list says %q: %s", spelled[0], read, spelled[1], group.Why)
			}
			held++
		}
	}
	if held < 51 {
		t.Errorf("the list held %d spellings", held)
	}
}

func TestAWallKeepsEveryPathInTheListAndLeavesTheRest(t *testing.T) {
	var listed wallList
	vectors(t, "wall.json", &listed)
	for _, one := range listed.Parts {
		kept := part{base: strings.TrimSuffix(Plain(one.Under), "/")}
		for _, path := range one.Kept {
			if !kept.covers(read(path, false)) {
				t.Errorf("%s does not keep %s", one.Under, path)
			}
		}
		for _, path := range one.Left {
			if kept.covers(read(path, false)) {
				t.Errorf("%s keeps %s", one.Under, path)
			}
		}
	}
	// A path with more segments than a path is read to is kept by every
	// wall, wherever it leads.
	staff := part{base: "/admin"}
	if staff.covers(read(strings.Repeat("/x", listed.Deepest), false)) || !staff.covers(read(strings.Repeat("/x", listed.Deepest+1), false)) {
		t.Errorf("a path is read to %d segments", listed.Deepest)
	}
	if listed.Deepest != deepest {
		t.Errorf("the list reads a path to %d segments, and this to %d", listed.Deepest, deepest)
	}
	// Of a path of many segments a wall writes where it stands no more
	// often than it reads segments, and that is not for each of them.
	long := strings.Repeat("/a", 4000)
	if written := testing.AllocsPerRun(10, func() { read(long, false) }); written > 4*deepest {
		t.Errorf("a wall read a path of 4000 segments with %.0f allocations", written)
	}
}

func TestAPatternIsTriedOnEveryPlaceAPathStandsAt(t *testing.T) {
	maps := part{pattern: regexp.MustCompile(`\.js\.map$`)}
	for path, kept := range map[string]bool{"/assets/app.js.map": true, "/assets/app.js.map/../x": true, "/assets/app.js": false} {
		if maps.covers(read(path, false)) != kept {
			t.Errorf("%s: kept %v", path, !kept)
		}
	}
}
