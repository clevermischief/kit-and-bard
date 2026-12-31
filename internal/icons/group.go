package icons

import "slices"

const (
	VariantPixels = 12   // pixels of 256 two icons may differ by and still be variants
	MaxVariants   = 24   // icons in one variant group, so a chain of small changes stays short
	MaxGrouped    = 2000 // icons compared for variants; the rest stay ungrouped
)

// Arrange folds icons with identical pixels into one entry and puts near-identical ones
// into numbered variant groups, each group right after its first member. Icons
// without pixels yet are left as they are. Nothing about a card changes: a folded
// reference stays in SameAs, so its uses still count.
func Arrange(list []Icon, prints map[string]Pixels) []Icon {
	out := make([]Icon, 0, len(list))
	at := map[string]int{} // pixel hash → index in out
	for _, icon := range list {
		p := prints[icon.Ref]
		icon.Width, icon.Height, icon.Frames = p.Width, p.Height, p.Frames
		i, seen := at[p.Hash]
		switch {
		case p.Hash == "":
			out = append(out, icon)
		case seen:
			out[i] = join(out[i], icon)
		default:
			at[p.Hash] = len(out)
			out = append(out, icon)
		}
	}
	slices.SortStableFunc(out, compare)
	numberGroups(out, prints)
	return placeGroups(out)
}

// join makes one entry of two identical icons. The one on more chapters keeps its
// reference, then one of Yoto's named icons; a Yoto name wins as in Merge.
func join(a, b Icon) Icon {
	if b.Count > a.Count || (b.Count == a.Count && b.Sources&FromYoto != 0 && a.Sources&FromYoto == 0) {
		a, b = b, a
	}
	if b.Title != "" && (a.Title == "" || (b.Sources&FromYoto != 0 && a.Sources&FromYoto == 0)) {
		a.Title = b.Title
	}
	a.Sources |= b.Sources
	a.Count += b.Count
	a.Uses = append(slices.Clip(a.Uses), b.Uses[:min(len(b.Uses), max(MaxUses-len(a.Uses), 0))]...)
	a.SameAs = append(append(slices.Clip(a.SameAs), b.Ref), b.SameAs...)
	return a
}

// numberGroups gives each variant group a number from 1, in list order; 0 is no group.
func numberGroups(list []Icon, prints map[string]Pixels) {
	u := variants(list, prints)
	numbers, next := map[int]int{}, 0
	for i := range list {
		root := u.find(i)
		if u.size[root] < 2 {
			continue
		}
		if numbers[root] == 0 {
			next++
			numbers[root] = next
		}
		list[i].Group = numbers[root]
	}
}

// variants joins icons of the same size whose first frames are near.
func variants(list []Icon, prints map[string]Pixels) *union {
	var candidates []int
	for i, icon := range list {
		if len(candidates) < MaxGrouped && prints[icon.Ref].Hash != "" {
			candidates = append(candidates, i)
		}
	}
	u := newUnion(len(list))
	for n, a := range candidates {
		pa := prints[list[a].Ref]
		for _, b := range candidates[n+1:] {
			pb := prints[list[b].Ref]
			if pa.Width == pb.Width && pa.Height == pb.Height && u.canJoin(a, b) && near(pa.First, pb.First) {
				u.join(a, b)
			}
		}
	}
	return u
}

// placeGroups moves each group's members up to just after its first one.
func placeGroups(list []Icon) []Icon {
	members := map[int][]Icon{}
	for _, icon := range list {
		if icon.Group != 0 {
			members[icon.Group] = append(members[icon.Group], icon)
		}
	}
	out := make([]Icon, 0, len(list))
	for _, icon := range list {
		switch m, ok := members[icon.Group]; {
		case icon.Group == 0:
			out = append(out, icon)
		case ok:
			out = append(out, m...)
			delete(members, icon.Group)
		}
	}
	return out
}

// near says whether two frames of the same size differ in at most VariantPixels pixels.
func near(a, b []byte) bool {
	if len(a) != len(b) || len(a)%4 != 0 {
		return false
	}
	diff := 0
	for i := 0; i < len(a); i += 4 {
		if [4]byte(a[i:i+4]) != [4]byte(b[i:i+4]) {
			if diff++; diff > VariantPixels {
				return false
			}
		}
	}
	return true
}

// union is a union-find over list positions; a group's root is its earliest member.
type union struct{ parent, size []int }

func newUnion(n int) *union {
	u := &union{parent: make([]int, n), size: make([]int, n)}
	for i := range n {
		u.parent[i], u.size[i] = i, 1
	}
	return u
}

func (u *union) find(i int) int {
	for u.parent[i] != i {
		u.parent[i] = u.parent[u.parent[i]]
		i = u.parent[i]
	}
	return i
}

func (u *union) canJoin(a, b int) bool {
	ra, rb := u.find(a), u.find(b)
	return ra != rb && u.size[ra]+u.size[rb] <= MaxVariants
}

func (u *union) join(a, b int) {
	ra, rb := u.find(a), u.find(b)
	if rb < ra {
		ra, rb = rb, ra
	}
	u.parent[rb] = ra
	u.size[ra] += u.size[rb]
}
