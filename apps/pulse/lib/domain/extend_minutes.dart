int extendSeconds(int minutes) {
  if (minutes < 1 || minutes > 1440) {
    throw RangeError.range(minutes, 1, 1440, 'minutes');
  }
  return minutes * 60;
}
