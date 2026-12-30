// Copyright 2024 The PipeCD Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package diff

import (
	"os"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestRenderNodeValue(t *testing.T) {
	var (
		mapOfPrimative = map[string]string{
			"one": "1",
			"two": "2",
		}
		mapOfMap = map[string]interface{}{
			"one": map[string]string{
				"one": "1-1",
				"two": "1-2",
			},
			"two": map[string]string{
				"one": "2-1",
				"two": "2-2",
			},
		}
		mapOfSlice = map[string]interface{}{
			"one": []string{"one-1", "one-2"},
			"two": []string{"two-1", "two-2"},
		}
		mapOfBool = map[string]interface{}{
			"false": false,
			"true":  true,
		}
	)

	testcases := []struct {
		name     string
		value    reflect.Value
		expected string
	}{
		{
			name:     "int value",
			value:    reflect.ValueOf(1),
			expected: "1",
		},
		{
			name:     "float value",
			value:    reflect.ValueOf(1.25),
			expected: "1.25",
		},
		{
			name:     "string value",
			value:    reflect.ValueOf("hello"),
			expected: "hello",
		},
		{
			name:     "bool value (true)",
			value:    reflect.ValueOf(true),
			expected: "true",
		},
		{
			name:     "bool value (false)",
			value:    reflect.ValueOf(false),
			expected: "false",
		},
		{
			name: "slice of primitive elements",
			value: func() reflect.Value {
				v := []int{1, 2, 3}
				return reflect.ValueOf(v)
			}(),
			expected: `- 1
- 2
- 3`,
		},
		{
			name: "slice of interface",
			value: func() reflect.Value {
				v := []interface{}{
					map[string]int{
						"1-one": 1,
						"2-two": 2,
					},
					map[string]int{
						"3-three": 3,
						"4-four":  4,
					},
				}
				return reflect.ValueOf(v)
			}(),
			expected: `- 1-one: 1
  2-two: 2
- 3-three: 3
  4-four: 4`,
		},
		{
			name: "simple map",
			value: reflect.ValueOf(map[string]string{
				"one": "one-value",
				"two": "two-value",
			}),
			expected: `one: one-value
two: two-value`,
		},
		{
			name: "nested map",
			value: func() reflect.Value {
				v := map[string]interface{}{
					"1-number":           1,
					"2-string":           "hello",
					"3-map-of-primitive": mapOfPrimative,
					"4-map-of-map":       mapOfMap,
					"5-map-of-slice":     mapOfSlice,
					"6-slice":            []string{"a", "b"},
					"7-string":           "hi",
				}
				return reflect.ValueOf(v)
			}(),
			expected: `1-number: 1
2-string: hello
3-map-of-primitive:
  one: 1
  two: 2
4-map-of-map:
  one:
    one: 1-1
    two: 1-2
  two:
    one: 2-1
    two: 2-2
5-map-of-slice:
  one:
    - one-1
    - one-2
  two:
    - two-1
    - two-2
6-slice:
  - a
  - b
7-string: hi`,
		},
		{
			name:  "map of bool",
			value: reflect.ValueOf(mapOfBool),
			expected: `false: false
true: true`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := renderNodeValue(tc.value, "")
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestRenderNodeValueComplex(t *testing.T) {
	// Complex node. Note that the keys in the yaml file must be in order.
	objs, err := loadUnstructureds("testdata/complex-node.yaml")
	require.NoError(t, err)
	require.Equal(t, 1, len(objs))

	root := reflect.ValueOf(objs[0].Object)
	got, _ := renderNodeValue(root, "")

	data, err := os.ReadFile("testdata/complex-node.yaml")
	require.NoError(t, err)
	assert.Equal(t, string(data), got)
}

func TestRenderPrimitiveValue(t *testing.T) {
	testcases := []struct {
		name     string
		value    interface{}
		expected string
	}{
		{
			name:     "string",
			value:    "hello",
			expected: "hello",
		},
		{
			name:     "int",
			value:    1,
			expected: "1",
		},
		{
			name:     "float",
			value:    1.25,
			expected: "1.25",
		},
		{
			name: "pointer to int",
			value: func() *int {
				v := 1
				return &v
			}(),
			expected: "1",
		},
		{
			name: "map",
			value: map[string]int{
				"one": 1,
			},
			expected: "<map[string]int Value>",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			v := reflect.ValueOf(tc.value)
			got := RenderPrimitiveValue(v)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestRenderer_Render_MultiLineString(t *testing.T) {
	t.Parallel()

	rule := func(expr string) map[string]any {
		return map[string]any{
			"alert": "HighErrorRate",
			"expr":  expr,
		}
	}
	spec := func(rules ...any) unstructured.Unstructured {
		return unstructured.Unstructured{
			Object: map[string]any{
				"spec": map[string]any{"rules": rules},
			},
		}
	}

	testcases := []struct {
		name     string
		x, y     unstructured.Unstructured
		opts     []Option
		expected string
	}{
		{
			name: "changed value",
			x:    spec(rule("sum(errors)\n  /\nsum(requests) > 0.01")),
			y:    spec(rule("sum(errors)\n  /\nsum(requests) > 0.05")),
			expected: `spec:
  rules:
    -
      #spec.rules.0.expr
-     expr: sum(errors)
-         /
-       sum(requests) > 0.01
+     expr: sum(errors)
+         /
+       sum(requests) > 0.05

`,
		},
		{
			name: "from one line to more lines",
			x:    spec(rule("up == 0")),
			y:    spec(rule("up == 0\n  or\nabsent(up)")),
			expected: `spec:
  rules:
    -
      #spec.rules.0.expr
-     expr: up == 0
+     expr: up == 0
+         or
+       absent(up)

`,
		},
		{
			name: "value inside an added element",
			x:    spec(rule("up == 0")),
			y:    spec(rule("up == 0"), rule("sum(errors)\n  /\nsum(requests) > 0.05")),
			opts: []Option{WithEquateEmpty()},
			expected: `spec:
  rules:
    #spec.rules.1
+   - alert: HighErrorRate
+     expr: sum(errors)
+         /
+       sum(requests) > 0.05

`,
		},
		{
			name: "element of a list",
			x:    spec("echo one\necho two"),
			y:    spec("echo one\necho three"),
			expected: `spec:
  rules:
    #spec.rules.0
-   - echo one
-     echo two
+   - echo one
+     echo three

`,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			result, err := DiffUnstructureds(tc.x, tc.y, "test", tc.opts...)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, NewRenderer().Render(result.Nodes()))
		})
	}
}
