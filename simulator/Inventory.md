# Inventory in a Prim

Each prim has an inventory.
Each inventory item has at least the following 3 properties:

*  Name
*  Type (see below)
*  UUID

Currently there are 12 types of items in inventory:

Type | Value | Description
--- | --- | ---
INVENTORY_ALL|-1|Any inventory type.
INVENTORY_TEXTURE|0|texture
INVENTORY_SOUND|1|sound
INVENTORY_LANDMARK|3|landmark
INVENTORY_CLOTHING|5|clothing
INVENTORY_OBJECT|6|object
INVENTORY_NOTECARD|7|notecard
INVENTORY_SCRIPT|10|script
INVENTORY_BODYPART|13|body part
INVENTORY_ANIMATION|20|animation
INVENTORY_GESTURE|21|gesture
INVENTORY_SETTING|56|setting
INVENTORY_MATERIAL|57|material

## Structure

The suggested base inventory structure is:

```
type InventoryItem struct {
	Name    string // Name of the item
	Type    int    // Type of item
	UUID    string // The item's UUID
	Time    string // When the item was acquired
	Creator string // UUID of the creator
	Data    string // Inventory type specific
	Perms   [5]int // Various perms
}
```

Only three inventory types use the Data field.

### Script

This is either a path name to a script or the script text itself.  Pathnames always start with `/` or `.` and never start with `//`.

### Notecard

The data is simply the contents of the notecard.

### Object

The data is the JSON information for that object.

## Permissions

Second Life has 4 types of permissions:

Permissions|Value|Description
---|---|---
PERM_ALL|0x7FFFFFFF|Move/Modify/Copy/Transfer permissions
PERM_COPY|0x00008000|Copy permission
PERM_MODIFY|0x00004000|Modify permission
PERM_MOVE|0x00080000|Move permission
PERM_TRANSFER|0x00002000|Transfer permission

There are 5 categories associated with an inventory item (or object).

Category|Value|Description
---|---|---
MASK_BASE|0x00|The base permissions.
MASK_OWNER|0x01|Current owner permissions.
MASK_GROUP|0x02|Active group permissions.
MASK_EVERYONE|0x03|Permissions everyone has.
MASK_NEXT|0x04|Permissions the next owner will have.
MASK_COMBINED|0x10|Include object inventory contents when calculating perms. (Only used by `llGetObjectPermMask`.)

## LSL Functions

If item is missing from the prim's inventory then an error is shouted on DEBUG_CHANNEL unless otherwise noted.

### string llGetInventoryAcquireTime( string item );

Returns a string with the timestamp that the item was added to the prim's inventory.

Changin  the contents of a script or notecard (or recompiling a script) does not change its acquire time.

### key llGetInventoryCreator( string item );

Returns a key of the creator of the inventory item.

### string llGetInventoryName( integer type, integer number );

Returns a string that is the name of the inventory item number of type (0 based).
Returns an empty string if no item of the specified type is found in the prim's inventory (or there are less than or equal to number items of the type).  No error is shouted to DEBUG_CHANNEL.

### integer llGetInventoryNumber( integer type );

Returns an integer that is the number of items of a given type in the prims inventory.

### integer llGetInventoryType( string name );

Returns an integer that is the type of the inventory item name.

If name does not exist, INVENTORY_NONE is returned (no errors or messages are generated).

### key llGetInventoryKey( string name );

Returns a key that is the UUID of the inventory name

If name is not in inventory or is not copy, mod, trans then the return is NULL_KEY.

### integer llGetInventoryPermMask( string item, integer category );

Returns a bit field (an integer) of the requested permission category for the inventory item.


## Caveats

There is no limit to the number of items in inventory.

Each item must have a unique name. 

The time is in the UTC time zone in the format `YYYY-MM-DDThh:mm:ssZ`



