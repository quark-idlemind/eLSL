# Linkset Data

##Introduction

Linksets store up to 128KB of data as key/value pairs available
to LSL scripts. This data is attached to the root prim in the linkset
and survives transfer, script reset and object copying, it does not
count against the memory usage of any script. Once set, the only
way to erase it is via either the llLinksetDataReset or the
llLinksetDataDelete functions. Whenever a script successfully
modifies the linkset data using the llLinksetDataReset, llLinksetDataWrite
or llLinksetDataCreate functions a linkset_data event is fired in
all scripts in the linkset describing the action taken and key name
that was affected.

Only the actual key and value strings are used when computing the
amount of data used.  So "NAME=VALUE" would consume 9 bytes, 4 for
the key and 5 for the value  (possibly 11 if the NUL termination
is included).  The initial implementation can ignore the size limit.

Linkset data is not visible outside of a linkset; a script may only
access the linkset data for the linkset that it is running in.
Linkset data is not applicable to avatars.

When merging two linksets, both with linkset data, the new root's
data is preserved and the simulator makes an effort to move as many
of the key value pairs from the old root to the new. If there is
insufficient space for all data the simulator will discard some
data from the old root. The data selected for preservation may be
arbitrary.

## Implementation

LinksetData, while a property of the root prim, is stored in the Object structure:

```
type Object struct {
	Prims       []Prim
	LinksetData map[string]string
}
```

## Functions

### integer llLinksetDataWrite( string name, string value );
Creates or updates a key/value pair in the linksets datastore.

Returns an integer indicating success or failure. 0 is success, a positive number indicates failure.

Type | Param | Description
--- | --- | ---
string | name | Name of key.
string | value | String data to be associated with this key.

#### Caveats

If value is an empty string, the key is deleted from the linkset data.  Writing
"" to a key that is not there returns LINKSETDATA_NOTFOUND (4), as deleting a
missing key does.

Rewriting a key with the value it already has returns LINKSETDATA_NOUPDATE (5)
and fires no linkset_data event; the same holds for llLinksetDataWriteProtected
with the right password.  A wrong password, or a plain write to a protected key,
returns LINKSETDATA_EPROTECTED (3).  The linkset_data event of a protected key
carries an empty value.  (All measured in Second Life, 2026-12-13.)

#### Optimization

`llLinksetDataWrite(name, "")` should be replaced with `llLinksetDataDelete(name)`

### integer llLinksetDataWriteProtected( string name, string value, string pass );
Creates or updates a key/value pair in the linksets datastore secured by pass.

Returns an integer indicating success or failure. 0 is success, a
positive number indicates failure.

Type | Param | Description
--- | --- | ---
string | name | Name of key.
string | value | String data to be associated with this key.

### string llLinksetDataRead( string name );
Reads the value associated with a key from the linkset's key-value datastore.

Returns a string associated with the key. If the key does not exist,
an empty string is returned.

Type | Param | Description
--- | --- | ---
string | name | Name of key.
string | pass | Pass phrase for the key.

### string llLinksetDataReadProtected( string name, string pass );
Reads the value associated with a key from the linkset's key-value
datastore.

Returns a string associated with the key. If the key does not exist,
an empty string is returned.

Type | Param | Description
--- | --- | ---
string | name | Name of key.
string | pass | Pass phrase for the key.


### llLinksetDataDelete( string name );
Removes a key value pair from the linkset's datastore.

Type | Param | Description
--- | --- | ---
string | name | Name of key.

### list llLinksetDataDeleteFound( string pattern, string pass );
Finds and attempts to delete all keys in the data store that match
pattern.

Returns a list of the number of keys deleted or skipped.

Type | Param | Description
--- | --- | ---
string | pattern | A regular expression describing which keys to delete.
string | pass | Optional pass phrase to delete protected keys.

### llLinksetDataDeleteProtected( string name, string pass );
Removes a key value pair from the linkset's datastore.

Type | Param | Description
--- | --- | ---
string | name | Name of key.
string | pass | Optional pass phrase to delete protected keys.


### llLinksetDataReset( );
Erases all existing keys value pairs in the linkset's datastore.

### integer llLinksetDataAvailable( );
The number of bytes available in the linkset's datastore

Returns an integer with the number of bytes free in the datastore.

### integer llLinksetDataCountKeys( );
Returns the number of keys used in the datastore.

Returns an integer with the total number of keys in use.

### integer llLinksetDataCountFound( string pattern );
Returns the number of keys in the linkset datastore that match the
pattern supplied in the pattern.

Returns an integer count of the keys in the datastore that match
the supplied pattern.

Type | Param | Description
--- | --- | ---
string | pattern | An extended POSIX-based regular expression describing which keys to find.

### list llLinksetDataListKeys( integer first, integer count );
Return a list of keys currently in use in the linkset data.

Returns a list of keys stored in the linkset data.

Type | Param | Description
--- | --- | ---
integer | first | The (zero based) index of the first key to return.
integer | count | The maximum number of key names to return in the list.

### list llLinksetDataFindKeys( string regex, integer first, integer count );
Return a list of keys the linkset data which match the expression passed to the function.

Returns a list of keys matching regex stored in the linkset data.

Type | Param | Description
--- | --- | ---
string | regex | An extended POSIX-based regex expression to search for.
integer | first | The (zero based) index of the first key to return.The (zero based) index of the first key to return.
integer | count | The maximum number of key names to return in the list.The maximum number of key names to return in the list.

## Events

### linkset_data( integer action, string name, string value );

Type | Param | Description
--- | --- | ---
integer | action | Action taken on the linkset datastore
string | name | Name of key (empty on reset).
string | value | String data to be associated with this key. (empty on delete)

Action | Value | Description
--- | --- | ---
LINKSETDATA_RESET | 0 | The linkset's datastore has been cleared by a call to llLinksetDataReset.
LINKSETDATA_UPDATE | 1 | A key in the linkset's datastore has been assigned a new value with llLinksetDataWrite
LINKSETDATA_DELETE | 2 | A key in the linkset's datastore has been deleted. Either through a call to llLinksetDataDelete or llLinksetDataWrite with an empty value.
LINKSETDATA_MULTIDELETE | 3 | Name is a comma separated list of the keys in the linkset's datastore which have been deleted through a call to llLinksetDataDeleteFound.  Value is empty.
