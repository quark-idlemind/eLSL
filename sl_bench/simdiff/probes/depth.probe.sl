{
"pre": [
"integer to(integer n) { if (n == 0) return 0; return to(n - 1) + 1; }",
"integer to5(integer n, float a, vector v, string s, list l) { vector w = v; rotation r; if (n == 0) return 0; return to5(n - 1, a, w, s, l) + 1; }"
],
"sl": {
"i to(1020)": "1020",
"i to(1030)": "1030",
"i to(4000)": "4000",
"i to(5000)": "5000",
"i to(6000)": "6000",
"i to(8000)": "HALT slrun: Stack-Heap Collision",
"i to(12000)": "HALT slrun: Stack-Heap Collision",
"i to(20000)": "HALT slrun: Stack-Heap Collision",
"i to5(500, 1, <1,2,3>, \"a\", [1])": "500",
"i to5(1000, 1, <1,2,3>, \"a\", [1])": "1000",
"i to5(1500, 1, <1,2,3>, \"a\", [1])": "1500",
"i to5(2000, 1, <1,2,3>, \"a\", [1])": "2000",
"i to5(3000, 1, <1,2,3>, \"a\", [1])": "3000"
}
}