; Core bindings
(def error panic)
(def nil '())
(def nil? (lambda (l) (= l nil)))
(def list (lambda () rest-args))
(def list? (lambda (l) (= "list" (typeof l))))
(def symbol? (lambda (s) (= "symbol" (typeof s))))

; Runtime macro helper
(def defracro (racro (name args body) (def name (racro args body))))

; Compile-time macros
(defmacro defn (name args)
  (list def name
    (list lambda args
      (cond
        (nil? rest-args) nil
        (nil? (cdr rest-args)) (car rest-args)
        (cons do rest-args)))))

(defmacro += (name n) (list set! name (list + name n)))
(defmacro -= (name n) (list set! name (list - name n)))

; Lazy boolean monoids
(defmacro or ()
  (cond
    (nil? rest-args) false
    (nil? (cdr rest-args)) (car rest-args)
    (list cond (car rest-args) true (cons 'or (cdr rest-args)))))

(defmacro and ()
  (cond
    (nil? rest-args) true
    (nil? (cdr rest-args)) (car rest-args)
    (list cond (car rest-args) (cons 'and (cdr rest-args)) false)))

(defn not (b) (= false b))

; Recursion & combinators
(defn fix (f) (f f))
(defn id (x) x)
(defn inc (a) (+ a 1))

(def deep-map (fix (lambda (self f l)
  (cond
    (list? l)
      (cond
        (nil? l) nil
        (cons ((self self) f (car l)) ((self self) f (cdr l))))
    (f l)))))

(defn n-times (n f x)
  (cond
    (<= n 0) x
    (n-times (- n 1) f (f x))))

; Lists
(defn list-ref (i l)
  (cond
    (< i 0) (error "index < 0")
    (nil? l) (error "index out of bounds")
    (= i 0) (car l)
    (list-ref (- i 1) (cdr l))))

(defn range-impl (acc from to)
  (cond
    (> from to) acc
    (range-impl (cons to acc) from (- to 1))))
(def range (range-impl nil))

(defn take (n l)
  (cond
    (<= n 0) nil
    (nil? l) nil
    (cons (car l) (take (- n 1) (cdr l)))))

(defn drop (n l)
  (cond
    (<= n 0) l
    (nil? l) nil
    (drop (- n 1) (cdr l))))

(defn map (f l)
  (cond
    (nil? l) nil
    (cons (f (car l)) (map f (cdr l)))))

(defn map-reverse-impl (acc f l)
  (cond
    (nil? l) acc
    (map-reverse-impl (cons (f (car l)) acc) f (cdr l))))
(def map-reverse (map-reverse-impl nil))
(defn map-tco (f l) (reverse (map-reverse f l)))

(defn zip-with (f xs ys)
  (cond
    (or (nil? xs) (nil? ys)) nil
    (cons (f (car xs) (car ys)) (zip-with f (cdr xs) (cdr ys)))))

(defn repeat (n x)
  (cond
    (<= n 0) nil
    (cons x (repeat (- n 1) x))))

(defn intersperse (e l)
  (cond
    (nil? l) nil
    (nil? (cdr l)) l
    (cons (car l) (cons e (intersperse e (cdr l))))))

(defn filter (f l)
  (cond
    (nil? l) nil
    (f (car l)) (cons (car l) (filter f (cdr l)))
    (filter f (cdr l))))

(defn filter-reverse-impl (acc f l)
  (cond
    (nil? l) acc
    (filter-reverse-impl
      (cond (f (car l)) (cons (car l) acc) acc)
      f
      (cdr l))))
(def filter-reverse (filter-reverse-impl nil))
(defn filter-tco (f l) (reverse (filter-reverse f l)))

(defn reduce (f acc l)
  (cond
    (nil? l) acc
    (reduce f (f acc (car l)) (cdr l))))
(def foldl reduce)

(defn foldr (f acc l)
  (cond
    (nil? l) acc
    (f (foldr f acc (cdr l)) (car l))))

(defn append (a b) (foldr (lambda (acc v) (cons v acc)) b a))
(defn append-reverse (a b)
  (cond
    (nil? a) b
    (append-reverse (cdr a) (cons (car a) b))))
(def length (reduce (lambda (acc _) (+ acc 1)) 0))
(def reverse (reduce (lambda (acc x) (cons x acc)) nil))
(def concat (reduce (lambda (acc e) (append acc e)) nil))

(defn all (f l)
  (cond
    (nil? l) true
    (f (car l)) (all f (cdr l))
    false))

(defn any (f l)
  (cond
    (nil? l) false
    (f (car l)) true
    (any f (cdr l))))

(defn contains? (elem l) (any (lambda (e) (= e elem)) l))

(defn distinct (l)
  (cond
    (nil? l) nil
    (contains? (car l) (cdr l)) (distinct (cdr l))
    (cons (car l) (distinct (cdr l)))))

(defn distinct-reverse-impl (acc l)
  (cond
    (nil? l) acc
    (contains? (car l) (cdr l)) (distinct-reverse-impl acc (cdr l))
    (distinct-reverse-impl (cons (car l) acc) (cdr l))))
(def distinct-reverse (distinct-reverse-impl nil))
(defn distinct-tco (l) (reverse (distinct-reverse l)))

; Imperative control macros (powered by TCO + fix, hygiene via space-containing symbol)
(defmacro while (condition)
  (do
    (def self-sym (symbol "while self"))
    (list fix
      (list lambda (list self-sym)
        (list cond condition
          (append (cons do rest-args) (list (list self-sym self-sym)))
          nil)))))

(defmacro when (condition)
  (list cond condition (cons do rest-args) nil))

(defn apply (f args) (eval (cons f args)))

; Pattern matching (library-only, no core changes)
(defn maybe-append (a b)
  (cond
    (= a false) false
    (= b false) false
    (append a b)))

(defn pm-codegen (t v)
  (cond
    (symbol? t)
      (cond
        (= t '_) nil
        (list t (list quote v)))
    (list? t)
      (cond
        (not (list? v)) false
        (and (nil? t) (nil? v)) nil
        (nil? t) false
        (= '& (car t))
          (cond
            (nil? (cdr t)) (error "expected symbol after & in pattern")
            (not (nil? (cdr (cdr t)))) (error "expected exactly one symbol after & in pattern")
            (not (symbol? (car (cdr t)))) (error (++ "expected symbol after & in pattern, got " (car (cdr t))))
            (= (car (cdr t)) '_) nil
            (list (car (cdr t)) (list quote v)))
        (nil? v) false
        (maybe-append (pm-codegen (car t) (car v)) (pm-codegen (cdr t) (cdr v))))
    (= t v) nil
    false))

(defn pm-final (t v)
  (def code (pm-codegen t v))
  (cond
    (= code false) false
    (list do (cons def code) true)))

(defn match? (t v) (not (= false (pm-codegen t v))))

(defracro pm (t v) (eval (pm-final t v)))
