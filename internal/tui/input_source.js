ObjC.import('Carbon');

function property(source, key) {
    return ObjC.unwrap(ObjC.castRefToObject($.TISGetInputSourceProperty(source, key)));
}

function sourceID(source) {
    return property(source, $.kTISPropertyInputSourceID);
}

function run(args) {
    const current = $.TISCopyCurrentKeyboardInputSource();
    const original = sourceID(current);
    if (args[0] === 'ascii') {
        if (!property(current, $.kTISPropertyInputSourceIsASCIICapable)) {
            // Return the original ID even if TIS cannot switch layouts.
            $.TISSelectInputSource($.TISCopyCurrentASCIICapableKeyboardInputSource());
        }
        return original;
    }
    const target = args[1];
    if (args[0] !== 'restore' || !target || target === original) return;

    // Enabled sources only. Input methods can expose a non-selectable parent
    // as well as a selectable mode, so match the exact ID.
    const list = ObjC.castRefToObject($.TISCreateInputSourceList(null, false));
    for (let i = 0; i < list.count; i++) {
        const source = list.objectAtIndex(i);
        if (sourceID(source) === target && property(source, $.kTISPropertyInputSourceIsSelectCapable)) {
            $.TISSelectInputSource(source);
            return;
        }
    }
}
