// Copyright 2025 UMH Systems GmbH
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

package s6rules_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/s6/s6rules"
)

var _ = Describe("The status words", func() {
	It("are each defined once", func() {
		const reason = "reason"

		words := append(stringConstants("statuswords.go"),
			string(s6rules.StatusCannotRegister(reason)),
			string(s6rules.StatusCannotWriteFiles(reason)),
			string(s6rules.StatusCannotLink(reason)),
		)

		expectUnique(words)
	})

	DescribeTable("end with the reason when a step fails",
		func(word func(string) s6rules.StatusWord) {
			Expect(string(word("no space left on device"))).To(HaveSuffix(": no space left on device"))
		},
		Entry("register", s6rules.StatusCannotRegister),
		Entry("write files", s6rules.StatusCannotWriteFiles),
		Entry("link", s6rules.StatusCannotLink),
	)
})

// stringConstants returns the value of every string constant declared in the
// source file, so that a new constant is checked without being listed here.
func stringConstants(sourceFile string) []string {
	file, err := parser.ParseFile(token.NewFileSet(), sourceFile, nil, parser.SkipObjectResolution)
	if err != nil {
		Fail(err.Error())

		return nil
	}

	var values []string

	for _, declaration := range file.Decls {
		constants, ok := declaration.(*ast.GenDecl)
		if !ok || constants.Tok != token.CONST {
			continue
		}

		for _, spec := range constants.Specs {
			values = append(values, stringLiterals(spec)...)
		}
	}

	Expect(values).NotTo(BeEmpty(), sourceFile)

	return values
}

func stringLiterals(spec ast.Spec) []string {
	var values []string

	ast.Inspect(spec, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return true
		}

		value, err := strconv.Unquote(literal.Value)
		Expect(err).NotTo(HaveOccurred())

		values = append(values, value)

		return true
	})

	return values
}

func expectUnique(values []string) {
	seen := map[string]bool{}

	for _, value := range values {
		Expect(seen).NotTo(HaveKey(value))
		seen[value] = true
	}
}
