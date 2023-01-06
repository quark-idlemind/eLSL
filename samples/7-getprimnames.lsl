// $getPrimNames

// getPrimNames assignes link numbers to variables based on the child prim's
// name.  Syntax is ``"Name OfiPrim" variable''.  There can only be one call to
// $getPrimNames in a single script.  If multiple children have the same name
// then the first one encountered is used.
$getPrimNames(! "Face" facePrim, "Back" backPrim);

default {
	state_entry(){}
}

// integer facePrim;
// 
// integer backPrim;
// 
// _getPrimNames() {
//     integer _gpnN = llGetNumberOfPrims();
//     integer _gpnP;
//     while (++_gpnP <= _gpnN) {
//         string __gpnName = llGetLinkName(_gpnP);
//         if (__gpnName == "Face" && facePrim == 0)
//             facePrim = _gpnP;
//         else if (__gpnName == "Back" && backPrim == 0)
//             backPrim = _gpnP;
//     }
//     
//     if (facePrim == 0)
//         llOwnerSay("Required prim 'Face' is missing");
// }
// 
// 
// default {
//     state_entry() {
//         _getPrimNames();
//     }
// }
