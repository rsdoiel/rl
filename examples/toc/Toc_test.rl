; The tests of Toc. They are compiled with Toc, so they can call its private
; procedures, such as anchor and heading-level.
(module Toc
  (import Test)
  ; expect reports an error unless got is the string want.
  (define (expect t what got want)
    (if (Strings.equal got want)
        #t
        (Test.error t (Fmt.sprintf "%s: got %v, want %v" what got want))))
  ; toc is the table of contents, to depth, of a document given as its lines.
  (define (toc doc depth) (table (headings (Strings.join doc "\n")) depth))
  ; expect-toc reports an error unless the table of contents of doc is want.
  (define (expect-toc t doc depth want)
    (expect t
            "toc"
            (Strings.join (toc doc depth) "\n")
            (Strings.join want "\n")))
  (define (test-heading-level t)
    (begin (if (= (heading-level "# Title") 1) #t (Test.error t "# Title"))
      (if (= (heading-level "###\tTabbed") 3) #t (Test.error t "###\tTabbed"))
      (if (= (heading-level "#hashtag") 0) #t (Test.error t "#hashtag"))
      (if (= (heading-level "####### seven") 0) #t (Test.error t "seven #s"))
      (if (= (heading-level "plain text") 0) #t (Test.error t "plain text"))))
  (define (test-anchor t)
    (begin (expect t "spaces" (anchor "A program") "a-program")
      (expect t "punctuation" (anchor "Test, vet and fmt!") "test-vet-and-fmt")
      (expect t "code" (anchor "`rl fmt` options") "rl-fmt-options")
      (expect t "beyond ASCII" (anchor "Café menu") "café-menu")))
  (define (test-closing-sequence t)
    (begin (expect t "closing #s" (strip-closing "Title ##") "Title")
      (expect t "C#" (strip-closing "Learn C#") "Learn C#")))
  (define (test-table t)
    (expect-toc t
                (list "# Guide"
                      ""
                      "Some text."
                      ""
                      "## Install"
                      "## Use it ##"
                      "### Options")
                6
                (list "- [Guide](#guide)"
                      "  - [Install](#install)"
                      "  - [Use it](#use-it)"
                      "    - [Options](#options)")))
  (define (test-depth t)
    (expect-toc t
                (list "# Guide" "## Install" "### Options")
                2
                (list "- [Guide](#guide)" "  - [Install](#install)")))
  (define (test-top-level t)
    (expect-toc t
                (list "## One" "### Two" "## Three")
                6
                (list "- [One](#one)" "  - [Two](#two)" "- [Three](#three)")))
  (define (test-code-blocks t)
    (expect-toc t
                (list "# Shell" "```sh" "# a comment" "```" "## After")
                6
                (list "- [Shell](#shell)" "  - [After](#after)")))
  (define (test-same-text t)
    (expect-toc t
                (list "## Example" "## Example" "## Example")
                6
                (list "- [Example](#example)"
                      "- [Example](#example-1)"
                      "- [Example](#example-2)"))))
