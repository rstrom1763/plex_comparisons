export function isResolutionPair(group) {
    if (group.length !== 2) return false;

    const hash = group[0].hash?.trim();
    if (hash && hash === group[1].hash?.trim()) return false;

    // The movie query can label a NULL width as 4K while returning width 0.
    if (group.some(item => item.width === 0)) return false;

    const resolutions = group.map(item => item.resolution?.trim().toLowerCase());
    return resolutions.includes('1080p') &&
        (resolutions.includes('4k') || resolutions.includes('2160p'));
}
