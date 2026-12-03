package workbench

import (
	"fmt"
	"math"
	"sort"
)

// distinctTol：两条证据的位置相差超过该阈值（像素）才认定为不同接法；
// 阈值以内的亚像素偏差视为测量噪声，归并到同一物理位置。
const distinctTol = 1.5

// adjacency 是无向配准图的邻接表。同一对原片可能有多条平行标记边，
// 在路径枚举时按对端节点去重，避免相同节点路径被重复计数。
type adjacency map[int][]markerEdge

func buildGraph(edges []markerEdge) adjacency {
	g := adjacency{}
	for _, e := range edges {
		g[e.a] = append(g[e.a], e)
		g[e.b] = append(g[e.b], e)
	}
	return g
}

// evidence 是某条从原片到参考帧（下标 0）的路径推出的位置估计。
type evidence struct {
	dx, dy  float64
	path    []int
	edgeIDs []int
}

// allPaths 枚举 start 到参考帧 0 的所有简单路径，按节点序列去重；
// 平行标记边只影响边的选取，不重复计数相同的节点路径。
func allPaths(g adjacency, start, n int) [][]int {
	var paths [][]int
	visited := make([]bool, n)
	var walk func(node int, trail []int)
	walk = func(node int, trail []int) {
		visited[node] = true
		trail = append(trail, node)
		if node == 0 {
			paths = append(paths, append([]int(nil), trail...))
			visited[node] = false
			return
		}
		neighbors := map[int]bool{}
		nextEdges := []markerEdge{}
		for _, e := range g[node] {
			o := otherEnd(e, node)
			if !neighbors[o] {
				neighbors[o] = true
				nextEdges = append(nextEdges, e)
			}
		}
		sort.Slice(nextEdges, func(i, j int) bool {
			return otherEnd(nextEdges[i], node) < otherEnd(nextEdges[j], node)
		})
		for _, e := range nextEdges {
			o := otherEnd(e, node)
			if !visited[o] {
				walk(o, trail)
			}
		}
		visited[node] = false
	}
	walk(start, []int{})
	return paths
}

func otherEnd(e markerEdge, node int) int {
	if e.a == node {
		return e.b
	}
	return e.a
}

// edgeVector 返回沿 node→neighbor 方向的内容位移（neighbor 减 node）。
func edgeVector(e markerEdge, node, neighbor int) (dx, dy float64) {
	if e.b == neighbor && e.a == node {
		return e.dx, e.dy
	}
	return -e.dx, -e.dy
}

// pathEvidence 沿节点路径（start → … → 参考帧 0）累加位移。
// 边向量 e 定义为 b 端减 a 端（b>a）；沿 start→0 方向遍历时，若
// 下行到编号更小的端，edgeVector 已对该边取反。最后得到的是
// "从 start 走向 0 的位移"，而 start 相对参考帧的位移是其相反数。
func pathEvidence(edges []markerEdge, path []int) evidence {
	var walkDX, walkDY float64
	var ids []int
	for i := 0; i < len(path)-1; i++ {
		node, next := path[i], path[i+1]
		for id, e := range edges {
			if (e.a == node && e.b == next) || (e.a == next && e.b == node) {
				ex, ey := edgeVector(e, node, next)
				walkDX += ex
				walkDY += ey
				ids = append(ids, id)
				break
			}
		}
	}
	return evidence{dx: -walkDX, dy: -walkDY, path: append([]int(nil), path...), edgeIDs: ids}
}

// RegistrationReport 描述标记配准的求解过程与离群配对。
type RegistrationReport struct {
	Mode     string        `json:"mode"`
	Points   []MarkerPoint `json:"points"`
	Outliers []OutlierPair `json:"outliers"`
	Edges    []EdgeReport  `json:"edges"`
}

// OutlierPair 标出与一致证据冲突、未被采用的同名配对。
type OutlierPair struct {
	Name   string  `json:"name"`
	PlaneA string  `json:"planeA"`
	PlaneB string  `json:"planeB"`
	Dx     float64 `json:"dx"`
	Dy     float64 `json:"dy"`
	Reason string  `json:"reason"`
}

// EdgeReport 给出每条配对边的位移与是否被采用。
type EdgeReport struct {
	Name   string  `json:"name"`
	PlaneA string  `json:"planeA"`
	PlaneB string  `json:"planeB"`
	Dx     float64 `json:"dx"`
	Dy     float64 `json:"dy"`
	NCC    float64 `json:"ncc"`
	Kept   bool    `json:"kept"`
}

// cluster 是一组指向同一物理位置的路径证据。
type cluster struct {
	dx, dy  float64
	members []evidence
}

// groupEvidence 按"间距超过 distinctTol 才算不同接法"贪心分组，
// 阈值以内的亚像素偏差并入同一物理位置。
func groupEvidence(items []evidence) []cluster {
	used := make([]bool, len(items))
	var clusters []cluster
	for {
		seed := -1
		for i, u := range used {
			if !u {
				seed = i
				break
			}
		}
		if seed < 0 {
			break
		}
		var c cluster
		var sx, sy float64
		for i := range items {
			if used[i] {
				continue
			}
			d := math.Hypot(items[i].dx-items[seed].dx, items[i].dy-items[seed].dy)
			if d <= distinctTol {
				used[i] = true
				c.members = append(c.members, items[i])
				sx += items[i].dx
				sy += items[i].dy
			}
		}
		n := float64(len(c.members))
		c.dx, c.dy = sx/n, sy/n
		clusters = append(clusters, c)
	}
	sort.SliceStable(clusters, func(i, j int) bool {
		if len(clusters[i].members) != len(clusters[j].members) {
			return len(clusters[i].members) > len(clusters[j].members)
		}
		if clusters[i].dx != clusters[j].dx {
			return clusters[i].dx < clusters[j].dx
		}
		return clusters[i].dy < clusters[j].dy
	})
	return clusters
}

// solveRegistration 用标记边求每张原片相对参考帧的位移。
// 一致证据足以确定唯一位置则保留该层并标出离群配对；
// 两种接法等势、无法区分时拒绝该组配准。
func solveRegistration(stack []frame, edges []markerEdge, points []MarkerPoint) (RegistrationReport, error) {
	n := len(stack)
	g := buildGraph(edges)
	shifts := make([]shift, n)
	report := RegistrationReport{
		Mode:     "marker",
		Points:   points,
		Edges:    []EdgeReport{},
		Outliers: []OutlierPair{},
	}

	for p := 1; p < n; p++ {
		paths := allPaths(g, p, n)
		if len(paths) == 0 {
			return report, fmt.Errorf("原片 %q 缺少连接到首张的标记证据，无法配准", stack[p].name)
		}
		ev := make([]evidence, 0, len(paths))
		for _, path := range paths {
			ev = append(ev, pathEvidence(edges, path))
		}
		clusters := groupEvidence(ev)
		// 两个最大簇等势 → 两种接法无法区分，拒绝整组。
		if len(clusters) > 1 && len(clusters[0].members) == len(clusters[1].members) {
			return report, fmt.Errorf("原片 %q 存在两组同等强度的接法，证据不足以区分，已拒绝该组配准", stack[p].name)
		}
		win := clusters[0]
		shifts[p] = shift{win.dx, win.dy}
	}
	for i := 1; i < n; i++ {
		stack[i].shift = shifts[i]
	}

	// 用确定的帧位移核对每条边。边是 b 相对 a 的内容位移，与
	// shift_b - shift_a 同号。与确定位置相差超过 distinctTol 才算
	// 真正冲突的离群；distinctTol 以内的亚像素噪声视为一致，保留。
	outliers := []OutlierPair{}
	for _, e := range edges {
		wantX := shifts[e.b].X - shifts[e.a].X
		wantY := shifts[e.b].V - shifts[e.a].V
		conflict := math.Abs(e.dx-wantX) > distinctTol || math.Abs(e.dy-wantY) > distinctTol
		if conflict {
			outliers = append(outliers, OutlierPair{
				Name:   e.name,
				PlaneA: stack[e.a].name,
				PlaneB: stack[e.b].name,
				Dx:     e.dx,
				Dy:     e.dy,
				Reason: fmt.Sprintf("与一致证据冲突：该配对推出的位置偏离确定位置超过 %.1f px", distinctTol),
			})
		}
		report.Edges = append(report.Edges, EdgeReport{
			Name: e.name, PlaneA: stack[e.a].name, PlaneB: stack[e.b].name,
			Dx: e.dx, Dy: e.dy, NCC: e.ncc, Kept: !conflict,
		})
	}
	report.Outliers = outliers
	return report, nil
}
