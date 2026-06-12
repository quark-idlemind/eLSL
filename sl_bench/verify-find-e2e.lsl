// End-to-end live-SL probe for work item 3 ($find for struct arrays):
// the $find(arr, Field: value) expression form and the two-target
// "idx, e = $find(arr, Field: value);" statement form, exercising the
// full lowering (not just llListFindStrided in isolation -- that was
// validated in WI4/verify-find-semantics.lsl).
//
// Struct array is populated at runtime (arr += $struct T{...}) per the
// TESTING DIRECTIVE, so the key field is genuinely (key)-typed.

$struct Person {
    ID key
    Name string
    Age integer
}

default {
    state_entry() {
        $struct Person []people;
        people += $struct Person{ID: "abc-123", Name: "Bob", Age: 30};
        people += $struct Person{ID: "def-456", Name: "Alice", Age: 25};

        // -- Expression form, leading field (key) --
        $struct Person *e1 = $find(people, ID: (key)"def-456");
        if (e1 != []) {
            llOwnerSay("\nRESULT: expr-leading-found " + e1.Name);
        } else {
            llOwnerSay("\nRESULT: expr-leading-found NOTFOUND");
        }

        // -- Expression form, non-leading field, not found --
        list e2 = $find(people, Name: "Carol");
        if (e2 == []) {
            llOwnerSay("\nRESULT: expr-nonleading-notfound EMPTY");
        } else {
            llOwnerSay("\nRESULT: expr-nonleading-notfound " + (string)llList2Integer(e2, 2));
        }

        // -- Two-target form: find, then update in place --
        integer idx;
        $struct Person *e3;
        idx, e3 = $find(people, ID: (key)"abc-123");
        llOwnerSay("\nRESULT: two-target-idx " + (string)idx);
        if (idx != -1) {
            people[idx].Age = e3.Age + 1;
        }
        llOwnerSay("\nRESULT: two-target-updated-age " + (string)llList2Integer(people, 2));

        // -- Two-target form: not found --
        integer idx2;
        idx2, $_ = $find(people, ID: (key)"zzz-999");
        llOwnerSay("\nRESULT: two-target-notfound-idx " + (string)idx2);

        llOwnerSay("DONE");
    }
}
