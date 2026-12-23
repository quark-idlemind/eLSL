{
"pre": [
"integer to(integer n) { if (n == 0) return 0; return to(n - 1) + 1; }",
"integer to5(integer n, float a, vector v, string s, list l) { vector w = v; rotation r; if (n == 0) return 0; return to5(n - 1, a, w, s, l) + 1; }",
"integer to3(integer n, integer a, integer b) { if (n == 0) return 0; return to3(n - 1, a, b) + 1; }",
"integer loc(integer n) { integer a = n; integer b = n; if (n == 0) return 0; return loc(n - 1) + 1; }"
],
"sl": {
"i to(6500)": "HALT slrun: Stack-Heap Collision",
"i to(7000)": "HALT slrun: Stack-Heap Collision",
"i to(7500)": "HALT slrun: Stack-Heap Collision",
"i to5(4000, 1, <1,2,3>, \"a\", [1])": "HALT slrun: Stack-Heap Collision",
"i to5(5000, 1, <1,2,3>, \"a\", [1])": "HALT slrun: Stack-Heap Collision",
"i to5(6000, 1, <1,2,3>, \"a\", [1])": "HALT slrun: Stack-Heap Collision",
"i to3(5000, 1, 2)": "5000",
"i to3(6000, 1, 2)": "HALT slrun: Stack-Heap Collision",
"i to3(7000, 1, 2)": "HALT slrun: Stack-Heap Collision",
"i loc(5000)": "HALT slrun: Stack-Heap Collision",
"i loc(6000)": "HALT slrun: Stack-Heap Collision",
"i loc(7000)": "HALT slrun: Stack-Heap Collision"
}
}