import 'package:flutter/material.dart';

enum ExpenseCategory {
  bandwidthTransit(
    value: 'bandwidth_transit',
    label: 'Bandwidth & Transit',
    description: 'IXP & upstream provider costs',
    icon: Icons.cloud_upload_outlined,
    accentColor: Color(0xFF0284C7),
  ),
  electricityFuel(
    value: 'electricity_fuel',
    label: 'Power & Fuel',
    description: 'Diesel, generator fuel & NEPA/utility',
    icon: Icons.local_gas_station_outlined,
    accentColor: Color(0xFFF59E0B),
  ),
  towerRent(
    value: 'tower_rent',
    label: 'Site Rent & Towers',
    description: 'Mast space & co-location rent',
    icon: Icons.cell_tower_outlined,
    accentColor: Color(0xFF8B5CF6),
  ),
  hardware(
    value: 'hardware',
    label: 'Hardware & Spares',
    description: 'MikroTik, radios, PoE & cabling',
    icon: Icons.router_outlined,
    accentColor: Color(0xFF10B981),
  ),
  staffSalary(
    value: 'staff_salary',
    label: 'Staff & Salaries',
    description: 'Field technicians & operational wages',
    icon: Icons.badge_outlined,
    accentColor: Color(0xFFEC4899),
  ),
  other(
    value: 'other',
    label: 'Other OPEX',
    description: 'General operational expenditures',
    icon: Icons.receipt_long_outlined,
    accentColor: Color(0xFF64748B),
  );

  const ExpenseCategory({
    required this.value,
    required this.label,
    required this.description,
    required this.icon,
    required this.accentColor,
  });

  final String value;
  final String label;
  final String description;
  final IconData icon;
  final Color accentColor;

  static ExpenseCategory fromValue(String value) {
    return ExpenseCategory.values.firstWhere(
      (c) => c.value == value,
      orElse: () => ExpenseCategory.other,
    );
  }
}
