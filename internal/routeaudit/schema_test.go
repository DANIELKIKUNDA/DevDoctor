package routeaudit

import (
	"strings"
	"testing"
)

func TestNestedSchemas(t *testing.T) {
	root := decodeYAML([]byte(`type: object
required: [items]
properties:
  items:
    type: array
    items:
      type: object
      required: [price]
      properties:
        price: {type: number}
        label: {type: string}
        active: {type: boolean, nullable: true}
`))
	rule, ok := schemaTree(root, root)
	if !ok {
		t.Fatal(root)
	}
	for _, tc := range []struct{ name, shape, code, location string }{
		{"optionalAbsent", "items:array items[0]:object items[0].price:integer", "", ""},
		{"optionalType", "items:array items[0]:object items[0].price:number items[0].label:boolean", "API_TYPE_MISMATCH", "items[0].label"},
		{"secondItem", "items:array items[0]:object items[0].price:integer items[1]:object", "API_FIELD_MISSING", "items[1].price"},
		{"wrongArray", "items:object", "API_TYPE_MISMATCH", "items"},
		{"emptyArray", "items:array", "", ""},
		{"nullable", "items:array items[0]:object items[0].price:integer items[0].active:null", "", ""},
		{"dynamic", "items:?", "API_BODY_UNKNOWN", "items"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Report{}
			r.compareShape(Call{Shape: tc.shape}, rule, false)
			if tc.code == "" {
				if len(r.APIIssues) != 0 {
					t.Fatal(r.APIIssues)
				}
			} else if len(r.APIIssues) != 1 || r.APIIssues[0].Code != tc.code || !strings.Contains(r.APIIssues[0].Message, tc.location) {
				t.Fatal(r.APIIssues)
			}
		})
	}
}
func TestYamlRejected(t *testing.T) {
	for _, tc := range []struct{ name, doc string }{{"duplicate", "a: 1\na: 2"}, {"alias", "a: &a 1\nb: *a"}, {"multi", "a: 1\n---\nb: 2"}, {"tag", "a: !test value"}, {"broken", "a: ["}} {
		t.Run(tc.name, func(t *testing.T) {
			if decodeYAML([]byte(tc.doc)) != nil {
				t.Fatal(tc.name)
			}
		})
	}
}
