# lisp-go

Интерпретатор Lisp-подобного языка, написанный на современном Go без внешних зависимостей. Поддерживает неизменяемые списки и интернированные символы, лексические замыкания с частичным применением, динамические функции (`dambda`), рантайм- и compile-time макросы (`racro` и `defmacro`), сопоставление с образцом, оптимизацию хвостовых вызовов (TCO) и итеративный вычислитель на явном стеке (`EvalIter`).

## Быстрый старт

Требуется Go 1.23+ (используется пакет стандартной библиотеки `unique` для интернирования символов).

```sh
# Запуск интерактивного REPL (stdlib загружается автоматически через go:embed)
go run ./cmd/lisp

# Запуск всех тестов с детектором гонок
go test -race ./...
```

### Команды REPL

- `:l <путь>` — загрузить и выполнить файл с кодом на Lisp в текущем окружении.
- `:s ei` — переключить режим вычисления между рекурсивным с TCO (`r>>`) и итеративным на явном стеке (`i>>`).
- `Ctrl+D` — выход.

```text
lisp-go REPL (:l <file> to load, :s ei to toggle iterative eval, Ctrl+D to exit)
r>> (+ 1 (* 2 3))
7
r>> (defn square (x) (* x x))
()
r>> (map-tco square (range 1 5))
(1 4 9 16 25)
r>> :s ei
eval_iter = true
i>> (reduce + 0 (range 1 100))
5050
```

## Возможности языка

### Типы и синтаксис

- Примитивы: `int` (`42`), `float` (`3.14`), `str` (`"привет"`), `bool` (`true` / `false`, регистрозависимо).
- Списки: `'(1 2 3)`, пустой список `()` (`nil` в stdlib). Запятые трактуются как пробелы, комментарии начинаются с `;` до конца строки.
- Символы: `'foo`, `(symbol "foo")`. Строка `"x"` и символ `x` — разные типы.
- Точечные пары запрещены: второй аргумент `cons` обязан быть списком.

### Встроенные операции, предикаты и особые формы

| Группа | Формы | Особенности |
|---|---|---|
| Арифметика и строки | `+`, `-`, `*`, `/`, `%`, `++` | Вариативная свёртка слева направо; `/` — целочисленное для `int`/`int` (`(/ 10 3) => 3`) и вещественное при наличии `float`; `(- 10) => 10`; `++` приводит аргументы к тексту без кавычек у строк |
| Предикаты | `=`, `>`, `<`, `>=`, `<=` | Вариативные, ленивые (short-circuit); `=` строгий по типам (`(= 1 1.0) => false`) |
| Списки и мета | `quote` (`'`), `cons`, `car`, `cdr`, `typeof`, `symbol`, `eval` | `car`/`cdr` от `nil` возвращают ошибку |
| Управление и I/O | `cond`, `do`, `print`, `read`, `panic` | В `cond` условия строго `bool`, одиночный последний аргумент — ветка `else` |
| Переменные | `def`, `set!` | Мультиарные последовательными парами (`(def a 1 b (+ a 1))`), возвращают `nil` |
| Функции и макросы | `lambda`, `dambda`, `racro`, `defmacro` | `lambda` поддерживает частичное применение и `rest-args` |

### Примеры

**Функции, замыкания и частичное применение:**
```lisp
(defn make-adder (k) (lambda (x) (+ x k)))
(def add10 (make-adder 10))
(add10 5)                            ; => 15

(defn add (a b) (+ a b))
((add 2) 7)                          ; => 9
```

**Макросы (`defmacro` и `racro`) и ленивая логика:**
```lisp
(or true (/ 1 0))                    ; => true (правая часть не вычисляется)
(and false (/ 1 0))                  ; => false

(defracro unless (c body) (cond c nil body))
(unless false (+ 2 3))               ; => 5
```

**Сопоставление с образцом (`pm`, `match?`):**
```lisp
(def obj '("point" 3 4))
(cond
  (pm '("rect" w h) obj) (* w h)
  (pm '("point" x y) obj) (+ x y)
  0)                                 ; => 7

(pm '(head & tail) '(10 20 30))      ; head = 10, tail = (20 30)
```

**Циклы (`while`, `when`) и хвостовые вызовы (TCO):**
```lisp
(def x 0)
(while (< x 10000) (+= x 1))
x                                    ; => 10000
```

**ООП на замыканиях:**
```lisp
(defn account (value)
  (defn add (x) (+= value x) value)
  (defn withdraw (x)
    (cond (> x value) (error "insufficient funds")
          (do (-= value x) value)))
  (lambda (msg) (eval msg)))

(def a (account 100))
((a 'withdraw) 40)                   ; => 60
(a 'value)                           ; => 60
```

## Стандартная библиотека

Встроена в бинарник из [stdlib/lib.ls](stdlib/lib.ls) и загружается автоматически при запуске REPL:

- Базовые: `nil`, `nil?`, `list`, `list?`, `symbol?`, `error`, `id`, `inc`, `fix`, `apply`
- Макросы: `defn`, `defracro`, `+=`, `-=`, `or`, `and`, `not`, `while`, `when`
- Списки: `range`, `take`, `drop`, `map`, `map-reverse`, `map-tco`, `filter`, `filter-reverse`, `filter-tco`, `reduce` (`foldl`), `foldr`, `append`, `append-reverse`, `concat`, `reverse`, `length`, `zip-with`, `repeat`, `intersperse`, `list-ref`, `all`, `any`, `contains?`, `distinct`, `distinct-tco`, `deep-map`, `n-times`
- Сопоставление с образцом: `pm`, `match?`, `pm-codegen`, `pm-final`

## Архитектура проекта

```text
lisp-go/
├── cmd/lisp/main.go          # Интерактивный REPL (:l, :s ei)
├── internal/
│   ├── ast/                  # Замкнутый интерфейс Value, List ADT, интернированный Symbol, Enum-ключевые слова, Show/Repr, Equal
│   ├── parser/               # UTF-8 парсер S-выражений (итеративный разбор списков, комментарии, сахар ')
│   ├── env/                  # Иерархия окружений (итеративные Get/Set, режимы AutoQuoting и ImmutableMode)
│   └── eval/                 # Рекурсивный Eval с TCO (lazyCall), итеративный EvalIter, racro, compile-time MacroExpand
└── stdlib/
    ├── lib.ls                # Стандартная библиотека на самом Lisp
    └── stdlib.go             # Встраивание lib.ls через //go:embed
```

### Инженерные решения

- **Строгие АТД**: `ast.Value` — замкнутый интерфейс; поля `List` и `Symbol` неэкспортируемы, доступ только через операции АТД.
- **Интернирование символов**: `ast.Symbol` использует `unique.Handle[string]` — сравнение за `O(1)`, потокобезопасность и автоматическая очистка GC.
- **Два движка вычисления**: рекурсивный `evalWithStrict` с внутренним `lazyCall`-трамплином (TCO) и итеративный `EvalIter` на явном стеке в куче (снимает кадр вызова до `push` тела — автоматический TCO и отсутствие Stack Overflow даже на глубокой нехвостовой рекурсии).
- **Инжектируемый I/O и настройки**: `eval.New(eval.WithIO(r, w), eval.WithEvalIter(...), eval.WithImmutableMode(...), eval.WithAutoQuoting(...))` — удобно тестировать `print`/`read` без подмены `os.Stdin`/`os.Stdout`.
