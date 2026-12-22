; Toc finds the headings of a Markdown document and makes a table of contents
; from them: a nested list of links to the headings' anchors.
(module Toc
  (import Strings Fmt)
  (export headings table)
  ; A Heading is one heading of the document: its level (1 to 6), its text, and
  ; the anchor a link to it uses.
  (record Heading level text anchor)
  ; Fmt.string gives a heading's text as a Markdown link, so Fmt.sprint and
  ; %v show a Heading that way.
  (method Heading
          (Fmt.string h)
          (string-append "[" (Heading-text h) "](#" (Heading-anchor h) ")"))
  ; between? says whether lo <= n <= hi. rl's core has < and > but not <=.
  (define (between? n lo hi) (if (< n lo) #f (not (> n hi))))
  ; blank? says whether byte b is a space or a tab.
  (define (blank? b) (if (= b 32) #t (= b 9)))
  ; count-hashes gives the index of the first byte at or after i that is not #.
  (define (count-hashes line i)
    (if (< i (string-length line))
        (if (= (string-byte-ref line i) 35) (count-hashes line (+ i 1)) i)
        i))
  ; heading-level gives 1 to 6 for a line that starts a heading, # to ######
  ; then a space or a tab, and 0 for any other line.
  (define (heading-level line)
    (let ((n (count-hashes line 0)))
      (if (between? n 1 6)
          (if (< n (string-length line))
              (if (blank? (string-byte-ref line n)) n 0)
              0)
          0)))
  ; closing-start steps back from i over the #s that end s.
  (define (closing-start s i)
    (if (> i 0)
        (if (= (string-byte-ref s (- i 1)) 35) (closing-start s (- i 1)) i)
        i))
  ; strip-closing drops an optional closing sequence, the #s in "## Title ##".
  ; They count only after a blank, so "C#" keeps its #.
  (define (strip-closing s)
    (let ((i (closing-start s (string-length s))))
      (if (= i (string-length s))
          s
          (if (= i 0)
              ""
              (if (blank? (string-byte-ref s (- i 1)))
                  (Strings.trim-space (Strings.sub s 0 i))
                  s)))))
  ; keep-rune? says whether an anchor keeps a code point: a lower-case letter,
  ; a digit, - or _, or anything beyond ASCII.
  (define (keep-rune? r)
    (if (between? r 97 122)
        #t
        (if (between? r 48 57) #t (if (= r 45) #t (if (= r 95) #t (> r 127))))))
  ; anchor-runes turns each space into - and drops the code points an anchor
  ; does not keep.
  (define (anchor-runes rs)
    (if (null? rs)
        (quote ())
        (let ((r (car rs)) (rest (anchor-runes (cdr rs))))
          (if (= r 32) (cons 45 rest) (if (keep-rune? r) (cons r rest) rest)))))
  ; anchor makes the anchor of a heading's text the way GitHub does: lower
  ; case, spaces to -, other punctuation dropped.
  (define (anchor text)
    (Strings.from-runes (anchor-runes (Strings.runes (Strings.to-lower text)))))
  ; member? says whether the string s is one of the strings in items.
  (define (member? s items)
    (if (null? items)
        #f
        (if (Strings.equal s (car items)) #t (member? s (cdr items)))))
  ; unique gives a, or a-1, a-2 and so on, the first one not in seen, so two
  ; headings with the same text get different anchors.
  (define (unique a seen n)
    (let ((candidate (if (= n 0) a (string-append a "-" (Strings.from-int n)))))
      (if (member? candidate seen) (unique a seen (+ n 1)) candidate)))
  ; heading-text gives the text of a heading of the level: what follows the
  ; #s, trimmed, without a closing sequence.
  (define (heading-text line level)
    (let ((after (Strings.sub line level (string-length line))))
      (strip-closing (Strings.trim-space after))))
  ; heading gives the Heading a line starts, or #f.
  (define (heading line seen)
    (let ((level (heading-level line)))
      (if (= level 0)
          #f
          (let ((text (heading-text line level)))
            (if (= (string-length text) 0)
                #f
                (make-Heading level text (unique (anchor text) seen 0)))))))
  ; fence-of gives the fence a line opens, ``` or ~~~, or #f.
  (define (fence-of line)
    (let ((t (Strings.trim-space line)))
      (if (Strings.has-prefix t "```")
          "```"
          (if (Strings.has-prefix t "~~~") "~~~" #f))))
  ; reverse-onto puts items, last first, in front of tail.
  (define (reverse-onto items tail)
    (if (null? items) tail (reverse-onto (cdr items) (cons (car items) tail))))
  ; collect walks the lines. fence is the fence of the code block the line is
  ; in, or #f; seen holds the anchors so far; found the headings, last first.
  (define (collect lines fence seen found)
    (if (null? lines)
        (reverse-onto found (quote ()))
        (let ((line (car lines)) (rest (cdr lines)))
          (if fence
              (collect rest
                       (if (Strings.has-prefix (Strings.trim-space line) fence)
                           #f
                           fence)
                       seen
                       found)
              (let ((opens (fence-of line)))
                (if opens
                    (collect rest opens seen found)
                    (let ((h (heading line seen)))
                      (if h
                          (collect rest
                                   #f
                                   (cons (Heading-anchor h) seen)
                                   (cons h found))
                          (collect rest #f seen found)))))))))
  ; headings gives the headings of a Markdown text, in order. A line in a
  ; fenced code block is never a heading.
  (define (headings text)
    (collect (Strings.split text "\n") #f (quote ()) (quote ())))
  ; keep gives the headings no deeper than depth.
  (define (keep hs depth)
    (if (null? hs)
        (quote ())
        (if (> (Heading-level (car hs)) depth)
            (keep (cdr hs) depth)
            (cons (car hs) (keep (cdr hs) depth)))))
  ; top gives the smallest level among the headings, or best if it is smaller.
  (define (top hs best)
    (if (null? hs)
        best
        (top (cdr hs)
             (if (< (Heading-level (car hs)) best)
                 (Heading-level (car hs))
                 best))))
  ; indent is two spaces for each level h is below level.
  (define (indent h level) (Strings.repeat "  " (- (Heading-level h) level)))
  ; lines writes each heading as an item of a Markdown list, two spaces of
  ; indent for each level below the top one.
  (define (lines hs level)
    (if (null? hs)
        (quote ())
        (cons (string-append (indent (car hs) level) "- " (Fmt.sprint (car hs)))
              (lines (cdr hs) level))))
  ; table gives the lines of the table of contents of the headings no deeper
  ; than depth.
  (define (table hs depth)
    (let ((kept (keep hs depth))) (lines kept (top kept 6)))))
