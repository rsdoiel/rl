; The tests of Greet: rl test runs them; they are never part of Greet.wasm.
(module Greet
  (import Test)
  (define (test-greeting t)
    (if (Strings.equal (greeting "rl") "Hello, rl!")
        #t
        (Test.error t "greeting is wrong")))
  (define (test-shout t)
    (if (Strings.equal (shout "rl") "HELLO, RL!")
        #t
        (Test.error t "shout is wrong"))))
