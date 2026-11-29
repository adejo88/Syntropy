import java.io.FileInputStream
import java.util.Properties

plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

android {
    namespace = "ng.com.syntropy.syntropy_pulse"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        applicationId = "ng.com.syntropy.pulse"
        minSdk = 26
        targetSdk = flutter.targetSdkVersion
        versionCode = flutter.versionCode
        versionName = flutter.versionName
    }

    flavorDimensions += "env"
    productFlavors {
        create("staging") {
            dimension = "env"
            applicationIdSuffix = ".staging"
        }
        create("production") {
            dimension = "env"
        }
    }

    signingConfigs {
        create("release") {
            val keyProps = rootProject.file("key.properties")
            if (keyProps.exists()) {
                val props = Properties()
                props.load(FileInputStream(keyProps))
                keyAlias = props.getProperty("keyAlias")
                keyPassword = props.getProperty("keyPassword")
                val storePath = props.getProperty("storeFile")
                if (storePath != null) {
                    storeFile = file(storePath)
                }
                storePassword = props.getProperty("storePassword")
            }
        }
    }

    buildTypes {
        release {
            val keyProps = rootProject.file("key.properties")
            signingConfig = if (keyProps.exists()) {
                signingConfigs.getByName("release")
            } else {
                // Fall back to debug signing when key.properties is not provided
                signingConfigs.getByName("debug")
            }
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}
