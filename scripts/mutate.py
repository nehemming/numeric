#!/usr/bin/env python3
"""Mutation-test the package: change the code one operator, constant or
statement at a time and see whether the tests notice.

    scripts/mutate.py [-full] [-j N] [-o DIR] [-recheck FILE] [PACKAGE-DIR] [FILE ...]

Run it from the repository root. PACKAGE-DIR defaults to "." and FILE to
every non-test source in it; for the database adapters:

    scripts/mutate.py encoding/nsql

Each mutant is applied through go's -overlay, so the working tree is never
changed, but do not edit the sources while a run is in progress. Results go
to DIR/results.jsonl (default mutants/, which git ignores), one line for each
mutant, with a status:

    killed     a test failed, which is what should happen
    survived   every test passed: either the change cannot alter a result,
               or the tests have a hole
    compile    the mutant did not build
    timeout    the tests ran too long, which counts as noticed

The tests are first run on the unchanged code, and nothing is judged if they
fail there. A run is interrupted safely and resumes where it stopped. -recheck FILE runs
again only the survivors listed in an earlier results file, which with -full
(the whole suite in place of -short) is how to confirm a survivor.

The mutations: relational, arithmetic, logical, bitwise and shift operators
swapped; every number raised and lowered by one; true and false swapped; a
negation dropped; an if condition negated; an assignment, continue or break
deleted.
"""
import argparse
import collections
import json
import os
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

OPERATORS = [
    (r'(?<![<>=!:+\-*/&|^])<=(?!=)', '<'), (r'(?<![<>=!\-])<(?![<=\-])', '<='),
    (r'(?<![<>=!])>=(?!=)', '>'), (r'(?<![<>=!\-])>(?![>=])', '>='),
    (r'==', '!='), (r'!=', '=='),
    (r' \+ ', ' - '), (r' - ', ' + '), (r'\+\+', '--'), (r'--', '++'),
    (r' \* ', ' + '), (r' / ', ' * '), (r' % ', ' / '),
    (r'&&', '||'), (r'\|\|', '&&'),
    (r'(?<![&|]) & (?![&|])', ' | '), (r'(?<![&|=]) \| (?![&|=])', ' & '),
    (r'<<', '>>'), (r'>>', '<<'),
    (r'\+= ', '-= '), (r'-= ', '+= '), (r'\|= ', '&= '),
    (r'\btrue\b', 'false'), (r'\bfalse\b', 'true'),
    (r'(?<=[(\s])!(?=[\w(])', ''),
]
NUMBER = re.compile(r'(?<![\w.])(\d+)(?![\w.])')
DELETED = '\t_ = 0 // deleted: '


def functions(lines):
    """Yield (first body line, end, name, one_line) for every function."""
    i = 0
    while i < len(lines):
        m = re.match(r'func (\([^)]*\) )?(\w+)', lines[i])
        if m:
            if '{' in lines[i] and lines[i].rstrip().endswith('}'):
                yield i, i + 1, m.group(2), True
            else:
                j = i
                while j < len(lines) and lines[j] != '}':
                    j += 1
                yield i + 1, j, m.group(2), False
                i = j
        i += 1


def places(lines):
    """Map each line of a function body to (function, text, n): the line is
    the n-th with that text in that function. This finds a line again after
    the file has been edited, where its number alone would not."""
    where, seen = {}, {}
    for start, end, name, _ in functions(lines):
        for ln in range(start, end):
            key = (name, lines[ln].strip())
            where[ln] = key + (seen.get(key, 0),)
            seen[key] = seen.get(key, 0) + 1
    return where


def blank_strings(code):
    """Blank out string, rune and raw-string literals, keeping the length."""
    return re.sub(r'"(\\.|[^"\\])*"|`[^`]*`|\'(\\.|[^\'\\])+\'', lambda m: ' ' * len(m.group(0)), code)


def mutants_of(name, lines):
    for first, end, func, one_line in functions(lines):
        for ln in range(first, end):
            line = lines[ln]
            code = line.split('//')[0]
            if not code.strip():
                continue
            rest = line[len(code):]
            scan = blank_strings(code)
            if one_line:  # only the body
                brace = scan.index('{')
                scan = ' ' * brace + scan[brace:]

            def mutant(new):
                return (name, ln, func, line.strip(), new)

            for pattern, replacement in OPERATORS:
                for m in re.finditer(pattern, scan):
                    yield mutant(code[:m.start()] + replacement + code[m.end():] + rest)
            for m in NUMBER.finditer(scan):
                value = int(m.group(1))
                yield mutant(code[:m.start()] + str(value + 1) + code[m.end():] + rest)
                if value > 0:
                    yield mutant(code[:m.start()] + str(value - 1) + code[m.end():] + rest)
            if one_line:
                continue
            m = re.match(r'(\s*(?:\} else )?if )([^;{]+)( \{\s*)$', code)
            if m:
                yield mutant(m.group(1) + '!(' + m.group(2) + ')' + m.group(3) + rest)
            stripped = code.rstrip()
            if re.match(r'\s*(continue|break)$', stripped) or (
                    ':=' not in code and re.match(r'\s*[\w\[\], .*()&]+ (=|\+=|-=|\|=) .*$', code)
                    and not re.match(r'\s*return\b', stripped)):
                yield mutant(DELETED + line.strip())


def main():
    ap = argparse.ArgumentParser(description=__doc__.split('\n')[0])
    ap.add_argument('-full', action='store_true', help='run the whole suite, not -short')
    ap.add_argument('-j', type=int, default=max(1, (os.cpu_count() or 2) // 2), help='mutants to test at once')
    ap.add_argument('-o', default='mutants', help='directory for results and scratch files')
    ap.add_argument('-recheck', metavar='FILE', help='run again the survivors in this results file')
    ap.add_argument('package', nargs='?', default='.')
    ap.add_argument('files', nargs='*')
    args = ap.parse_args()

    pkg = os.path.abspath(args.package)
    out = os.path.abspath(args.o)
    os.makedirs(out, exist_ok=True)
    names = args.files or sorted(
        f for f in os.listdir(pkg) if f.endswith('.go') and not f.endswith('_test.go') and f != 'doc.go')
    source = {f: open(os.path.join(pkg, f)).read().split('\n') for f in names}

    if args.recheck:
        mutants = []
        for row in map(json.loads, open(args.recheck)):
            if row['status'] != 'survived' or row['file'] not in source:
                continue
            lines = source[row['file']]
            # The line may have moved since: find it by its function and its
            # text, and by its place among lines with the same text there.
            where = places(lines)
            same = [ln for ln in sorted(where) if where[ln][:2] == (row['func'], row['old'])]
            if 'nth' in row:
                same = same[row['nth']:row['nth'] + 1]
            if not same:
                print(f"{row['file']}:{row['line']} is no longer in the source: {row['old']}")
                continue
            ln = min(same, key=lambda ln: abs(ln + 1 - row['line']))
            if len(same) > 1:
                print(f"{row['file']}:{row['line']} has {len(same)} lines like it in {row['func']}; "
                      f"taking line {ln + 1}: {row['old']}")
            indent = lines[ln][:len(lines[ln]) - len(lines[ln].lstrip())]
            new = DELETED + row['old'] if row['new'].startswith('_ = 0 // deleted') else indent + row['new']
            mutants.append((row['file'], ln, row['func'], row['old'], new))
        results = os.path.join(out, 'recheck.jsonl')
        if os.path.exists(results):
            os.remove(results)
    else:
        mutants = [m for f in names for m in mutants_of(f, source[f])]
        results = os.path.join(out, 'results.jsonl')
    done = sum(1 for _ in open(results)) if os.path.exists(results) else 0
    print(f'{len(mutants)} mutants, {done} already done', flush=True)

    command = ['go', 'test'] + ([] if args.full else ['-short']) + [
        '-count=1', '-failfast', '-vet=off', '-timeout', '900s' if args.full else '240s', '.']
    # -short cuts the generated tests to a tenth. A mutant needs them at
    # their normal size to be found, so the quick run puts the tenth back and
    # keeps only the rest of what -short leaves out.
    env = dict(os.environ)
    if not args.full:
        env.setdefault('NUMERIC_SOAK', '10')

    # Every mutant would count as caught if the tests failed without one.
    base = subprocess.run(command, cwd=pkg, env=env, capture_output=True, text=True, errors='replace')
    if base.returncode != 0:
        print('the tests fail on the unchanged code, so no mutant can be judged:\n'
              + (base.stdout + base.stderr)[-2000:], file=sys.stderr)
        return 1

    def run(i):
        name, ln, func, old, new = mutants[i]
        lines = list(source[name])
        lines[ln] = new
        changed = os.path.join(out, f'm{i}_{name}')
        overlay = os.path.join(out, f'o{i}.json')
        with open(changed, 'w') as f:
            f.write('\n'.join(lines))
        with open(overlay, 'w') as f:
            json.dump({'Replace': {os.path.join(pkg, name): changed}}, f)
        try:
            r = subprocess.run(command, cwd=pkg, env=dict(env, GOFLAGS='-overlay=' + overlay),
                               capture_output=True, text=True, errors='replace', timeout=1200)
            text = r.stdout + r.stderr
            if r.returncode == 0:
                status = 'survived'
            elif 'build failed' in text or 'setup failed' in text:
                status = 'compile'
            elif 'panic: test timed out' in text:
                status = 'timeout'
            else:
                status = 'killed'
        except subprocess.TimeoutExpired:
            status = 'timeout'
        os.remove(changed)
        os.remove(overlay)
        nth = places(source[name]).get(ln, (func, old, 0))[2]
        return dict(file=name, line=ln + 1, func=func, nth=nth, old=old, new=new.strip(), status=status)

    # Results are written in order, so a run that stops can pick up again.
    with ThreadPoolExecutor(args.j) as pool, open(results, 'a') as w:
        for row in pool.map(run, range(done, len(mutants))):
            w.write(json.dumps(row) + '\n')
            w.flush()

    rows = [json.loads(line) for line in open(results)]
    count = collections.Counter(r['status'] for r in rows)
    built = len(rows) - count['compile']
    caught = count['killed'] + count['timeout']
    print(f"{len(rows)} mutants, {built} built, {caught} caught"
          + (f" ({100 * caught / built:.1f}%)" if built else '') + f", {count['survived']} survived")
    for r in rows:
        if r['status'] == 'survived':
            print(f"{r['file']}:{r['line']} [{r['func']}]\n    - {r['old']}\n    + {r['new']}")
    return 0


if __name__ == '__main__':
    sys.exit(main())
