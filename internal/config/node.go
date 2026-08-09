package config

type nodeKind uint8

const (
	nodeNull nodeKind = iota
	nodeScalar
	nodeMap
	nodeSequence
)

type node struct {
	kind     nodeKind
	line     int
	scalar   any
	mapping  map[string]*node
	sequence []*node
}

func nullNode(line int) *node { return &node{kind: nodeNull, line: line} }
func scalarNode(line int, value any) *node {
	return &node{kind: nodeScalar, line: line, scalar: value}
}
func mapNode(line int) *node {
	return &node{kind: nodeMap, line: line, mapping: make(map[string]*node)}
}
func sequenceNode(line int) *node {
	return &node{kind: nodeSequence, line: line}
}
