; Greet is a library module: other modules import it.
(module Greet
  (import Strings)
  (export greeting shout)
  ; greeting is "Hello, NAME!".
  (define (greeting name) (string-append "Hello, " name "!"))
  ; shout is the greeting in capitals.
  (define (shout name) (Strings.to-upper (greeting name))))
