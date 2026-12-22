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
  ; blank? says whether byte b is a space or a tab.
  (define (blank? b) (or (= b 32) (= b 9)))
  ; count-hashes gives the index of the first byte at or after i that is not #.
  (define (count-hashes line i)
    (if (and (< i (string-length line)) (= (string-byte-ref line i) 35))
        (count-hashes line (+ i 1))
        i))
  ; heading-level gives 1 to 6 for a line that starts a heading, # to ######
  ; then a space or a tab, and 0 for any other line.
  (define (heading-level line)
    (let ((n (count-hashes line 0)))
      (if (and (<= 1 n)
               (<= n 6)
               (< n (string-length line))
               (blank? (string-byte-ref line n)))
          n
          0)))
  ; closing-start steps back from i over the #s that end s.
  (define (closing-start s i)
    (if (and (> i 0) (= (string-byte-ref s (- i 1)) 35))
        (closing-start s (- i 1))
        i))
  ; strip-closing drops an optional closing sequence, the #s in "## Title ##".
  ; They count only after a blank, so "C#" keeps its #.
  (define (strip-closing s)
    (let ((i (closing-start s (string-length s))))
      (cond ((= i (string-length s)) s)
            ((= i 0) "")
            ((blank? (string-byte-ref s (- i 1)))
             (Strings.trim-space (Strings.sub s 0 i)))
            (else s))))
  ; keep-rune? says whether an anchor keeps a code point: a lower-case letter,
  ; a digit, - or _, or anything beyond ASCII but the dashes, quotes and other
  ; marks of Unicode's General Punctuation block (U+2000 to U+206F).
  (define (keep-rune? r)
    (or (and (>= r 97) (<= r 122))
        (and (>= r 48) (<= r 57))
        (= r 45)
        (= r 95)
        (and (> r 127) (not (and (>= r 8192) (<= r 8303))))))
  ; anchor makes the anchor of a heading's text the way GitHub does: lower
  ; case, spaces to -, other punctuation dropped.
  (define (anchor text)
    (let* ((runes (Strings.runes (Strings.to-lower text)))
           (dashed (map (lambda (r) (if (= r 32) 45 r)) runes)))
      (Strings.from-runes (filter keep-rune? dashed))))
  ; unique gives a, or a-1, a-2 and so on, the first one not in seen, so two
  ; headings with the same text get different anchors.
  (define (unique a seen n)
    (let ((candidate (if (= n 0) a (string-append a "-" (Strings.from-int n)))))
      (if (member candidate seen) (unique a seen (+ n 1)) candidate)))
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
      (cond ((Strings.has-prefix t "```") "```")
            ((Strings.has-prefix t "~~~") "~~~")
            (else #f))))
  ; closes? says whether line closes the code block that fence opened.
  (define (closes? line fence)
    (Strings.has-prefix (Strings.trim-space line) fence))
  ; collect walks the lines. fence is the fence of the code block the line is
  ; in, or #f; seen holds the anchors so far; found the headings, last first.
  (define (collect lines fence seen found)
    (if (null? lines)
        (reverse found)
        (let* ((line (car lines))
               (rest (cdr lines))
               (h (if fence #f (heading line seen))))
          (cond (fence (collect rest
                                (if (closes? line fence) #f fence)
                                seen
                                found))
                ((fence-of line) (collect rest (fence-of line) seen found))
                (h (collect rest
                            #f
                            (cons (Heading-anchor h) seen)
                            (cons h found)))
                (else (collect rest #f seen found))))))
  ; headings gives the headings of a Markdown text, in order. A line in a
  ; fenced code block is never a heading.
  (define (headings text)
    (collect (Strings.split text "\n") #f (quote ()) (quote ())))
  ; top gives the smallest level among the headings, or best if it is smaller.
  (define (top hs best)
    (cond ((null? hs) best)
          ((< (Heading-level (car hs)) best)
           (top (cdr hs) (Heading-level (car hs))))
          (else (top (cdr hs) best))))
  ; indent is two spaces for each level h is below level.
  (define (indent h level) (Strings.repeat "  " (- (Heading-level h) level)))
  ; table gives the lines of the table of contents of the headings no deeper
  ; than depth: each a Markdown list item, indented by its level.
  (define (table hs depth)
    (let* ((kept (filter (lambda (h) (<= (Heading-level h) depth)) hs))
           (level (top kept 6)))
      (map (lambda (h) (string-append (indent h level) "- " (Fmt.sprint h)))
           kept))))
