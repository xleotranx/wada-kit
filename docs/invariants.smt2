; Run with z3 docs/invariants.smt2. Every check asks for a counterexample.
(set-logic QF_LIA)

; A single settings key. -1 means no queued operation, 0 means delete,
; positive integers stand for distinct JSON byte strings (including null).
(declare-const disk Int)
(declare-const flight Int)
(declare-const dirty Int)
(declare-const latest Int)
(declare-const edit Int)
(define-fun pick ((a Int) (b Int)) Int (ite (= a (- 1)) b a))
(define-fun valid ((d Int) (f Int) (q Int) (v Int)) Bool
  (= v (pick q (pick f d))))
(assert (and (>= disk 0) (>= flight (- 1)) (>= dirty (- 1)) (>= edit 0)))
; Base case
(push)
(assert (not (valid disk (- 1) (- 1) disk)))
(check-sat)
(pop)
; Inductive step. Check every permissible next operation.
(assert (valid disk flight dirty latest))
(push)
(assert (not (and
  (valid disk flight (ite (= edit latest) dirty edit) edit)
  (=> (= flight (- 1)) (valid disk dirty (- 1) latest))
  (valid (pick flight disk) (- 1) dirty latest)
  (valid disk (- 1) (pick dirty flight) latest)
  (=> (and (= flight (- 1)) (= dirty (- 1))) (= disk latest)))))
(check-sat)
(pop)
; A stale retry that overwrites the newer edit would break the invariant.
; The concrete witness is disk=1, flight=2 and dirty=0.

; A pipeline result starts with used=false and entries=0.
; The latch is set before calling user code, including reentrant commits.
(declare-const used Bool)
(declare-const entries Int)
(define-fun latch ((u Bool) (n Int)) Bool (= n (ite u 1 0)))
(push)
(assert (not (and (latch false 0)
  (=> (latch used entries) (latch true (ite used entries (+ entries 1)))))))
(check-sat)
(pop)

; Registration order survives removal. For any two surviving positions
; in the shorter slice, the original indices are strictly increasing.
(declare-const i Int)
(declare-const j Int)
(declare-const removed Int)
(define-fun original ((x Int)) Int (ite (< x removed) x (+ x 1)))
(assert (and (>= removed 0) (>= i 0) (< i j)))
(assert (not (and (< (original i) (original j))
  (distinct (original i) removed) (distinct (original j) removed))))
(check-sat)
