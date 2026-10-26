/// `straight_line_over_service_validity_v1` → `Straight line over service validity`.
String ledgerPolicyLabel(String policy) {
  final words = policy
      .split('_')
      .where((word) => !RegExp(r'^v\d+$').hasMatch(word))
      .join(' ');
  if (words.isEmpty) return policy;
  return '${words[0].toUpperCase()}${words.substring(1)}';
}
